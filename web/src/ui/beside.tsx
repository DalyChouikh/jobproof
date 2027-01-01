import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Glide } from './parts'

const gap = 8
const textOffset = 12

export interface Aside {
  key: string
  /** The number of its mark in the text. */
  place: number
  body: ReactNode
}

interface BesideProps {
  label: string
  head: ReactNode
  notes: Aside[]
  /** The marks may move when this changes. */
  text: unknown
}

/** The margin of a page. Each note lies beside its mark, or as near to it as there is room. */
export function Beside({ label, head, notes, text }: BesideProps) {
  const box = useRef<HTMLElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const top = useRef<HTMLDivElement>(null)
  const [{ tops, end }, place] = useState<{ tops: number[]; end: number }>({ tops: [], end: 0 })
  const marks = notes.map(({ place }) => place).join()

  useLayoutEffect(() => {
    const sides = box.current!.parentElement!
    const arrange = () => {
      const origin = sides.getBoundingClientRect().top
      let end = top.current!.offsetHeight + gap
      const tops = (marks ? marks.split(',') : []).map((mark, nth) => {
        const at = sides.querySelector(`[data-starts~="${mark}"]`)!.getBoundingClientRect().top
        const start = Math.max(end, at - origin - textOffset)
        end = start + (list.current!.children[nth] as HTMLElement).offsetHeight + gap
        return start
      })
      place({ tops, end })
    }
    arrange()
    const watcher = new ResizeObserver(arrange)
    watcher.observe(sides)
    watcher.observe(top.current!)
    return () => watcher.disconnect()
  }, [text, marks])

  return (
    <aside ref={box} className="margin glides" aria-label={label} style={{ minHeight: end }}>
      <Glide />
      <div ref={top}>{head}</div>
      <ul ref={list} className="beside">
        {notes.map(({ key, body }, index) => (
          <li key={key} style={{ transform: `translateY(${tops[index] ?? 0}px)` }}>
            {body}
          </li>
        ))}
      </ul>
    </aside>
  )
}
