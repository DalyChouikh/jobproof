import { levelValues, type Job, type Level, type Row } from '../api'
import { Mark } from '../ui/marks'
import { Glide } from '../ui/parts'
import type { Proofs } from './proofs'

const outcomes: Record<Level, string> = { can_apply: 'Met.', ask_first: 'Not clear.', cant_apply: 'Not met.' }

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

/** What decides comes first, and what is met comes last. */
const weightOf = ({ level }: Row) => -levelValues.indexOf(level)

export const Checks = ({ job, proofs }: { job: Job; proofs: Proofs }) => (
  <ul className="checks glides" aria-label="Checks">
    <Glide />
    {job.rows
      .toSorted((a, b) => weightOf(a) - weightOf(b))
      .map(row => (
        <li key={row.check + row.why}>
          <Check row={row} proofs={proofs} />
        </li>
      ))}
  </ul>
)
