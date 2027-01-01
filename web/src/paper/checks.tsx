import type { Job, Level, Row } from '../api'
import { Beside } from '../ui/beside'
import { Mark, verdicts } from '../ui/marks'
import { Action, Glide } from '../ui/parts'
import { FullCheck } from './full'
import type { Part } from './more'
import type { Proofs } from './proofs'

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
  const placeOf = ({ quote }: Row) => (quote ? proofs.quotes.indexOf(quote) : -1)
  const above = job.rows.filter(row => placeOf(row) < 0)
  const notes = job.rows
    .filter(row => placeOf(row) >= 0)
    .sort((a, b) => placeOf(a) - placeOf(b))
    .map(row => ({ key: row.check + row.why, place: placeOf(row), body: <Check row={row} proofs={proofs} /> }))
  const head = (
    <>
      <Verdict job={job} parts={parts} onJump={onJump} />
      {above.map(row => (
        <Check key={row.check + row.why} row={row} proofs={proofs} />
      ))}
    </>
  )
  return <Beside label="Checks" head={head} notes={notes} text={job} />
}
