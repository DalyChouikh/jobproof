import { useLayoutEffect, useRef, useState } from 'react'
import type { Job, Level, Row } from '../api'
import { Mark, verdicts } from '../ui/marks'
import { Action, Glide } from '../ui/parts'
import { FullCheck } from './full'
import type { Part } from './more'
import type { Proofs } from './proofs'

const gap = 8
const textOffset = 12

const outcomes: Record<Level, string> = { can_apply: 'Met.', ask_first: 'Not clear.', cant_apply: 'Not met.' }

interface VerdictProps {
  job: Job
  parts: Part[]
  onJump: (part: Part) => void
}

export function Verdict({ job, parts, onJump }: VerdictProps) {
  return (
    <>
      <div className="verdict">
        <Mark key={job.link} of={job.verdict ?? 'dot'} big />
        <div>
          <h3>{job.verdict ? verdicts[job.verdict].long : 'Not checked yet'}</h3>
          <p>
            {job.verdict && `Score ${job.score} of 100. `}
            {job.howChecked}
          </p>
        </div>
      </div>
      <FullCheck job={job} />
      {parts.length > 0 && (
        <div className="jumps">
          {parts.map(part => (
            <Action flat key={part.id} onClick={() => onJump(part)}>
              {part.title}
            </Action>
          ))}
        </div>
      )}
    </>
  )
}

interface CheckProps {
  row: Row
  proofs: Proofs
}

function Check({ row, proofs: { quotes, shown, show } }: CheckProps) {
  const { quote } = row
  const content = (
    <>
      <Mark of={row.level} />
      <span className="words">
        <b>{row.check}</b>
        <span>
          {row.why} <i className="hidden">{outcomes[row.level]}</i>
        </span>
      </span>
    </>
  )
  if (!quote || !quotes.includes(quote)) return <div className="check">{content}</div>
  return (
    <button type="button" className="check" aria-pressed={shown === quote} onClick={() => show(quote)}>
      {content}
    </button>
  )
}

export const Checks = ({ job, proofs }: { job: Job; proofs: Proofs }) => (
  <ul className="glides" aria-label="Checks">
    <Glide />
    {job.rows.map(row => (
      <li key={row.check + row.why}>
        <Check row={row} proofs={proofs} />
      </li>
    ))}
  </ul>
)

export function Margin({ job, proofs, parts, onJump }: VerdictProps & { proofs: Proofs }) {
  const box = useRef<HTMLElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const head = useRef<HTMLDivElement>(null)
  const [tops, setTops] = useState<number[]>([])
  const { quotes } = proofs
  const placeOf = (row: Row) => (row.quote ? quotes.indexOf(row.quote) : -1)
  const beside = job.rows.filter(row => placeOf(row) >= 0).sort((a, b) => placeOf(a) - placeOf(b))
  const above = job.rows.filter(row => placeOf(row) < 0)
  const places = beside.map(placeOf).join()

  useLayoutEffect(() => {
    const sides = box.current!.parentElement!
    const place = () => {
      const origin = sides.getBoundingClientRect().top
      let free = head.current!.offsetHeight + gap
      const wanted = places ? places.split(',') : []
      setTops(
        wanted.map((index, nth) => {
          const mark = sides.querySelector(`[data-starts~="${index}"]`)!
          const top = Math.max(free, mark.getBoundingClientRect().top - origin - textOffset)
          free = top + (list.current!.children[nth] as HTMLElement).offsetHeight + gap
          return top
        }),
      )
    }
    place()
    const watcher = new ResizeObserver(place)
    watcher.observe(sides)
    watcher.observe(head.current!)
    return () => watcher.disconnect()
  }, [job, places])

  return (
    <aside ref={box} className="margin glides" aria-label="Checks">
      <Glide />
      <div ref={head}>
        <Verdict job={job} parts={parts} onJump={onJump} />
        {above.map(row => (
          <Check key={row.check + row.why} row={row} proofs={proofs} />
        ))}
      </div>
      <ul ref={list} className="beside">
        {beside.map((row, index) => (
          <li key={row.check + row.why} style={{ transform: `translateY(${tops[index] ?? 0}px)` }}>
            <Check row={row} proofs={proofs} />
          </li>
        ))}
      </ul>
    </aside>
  )
}
