import { Fragment, memo, type ReactNode } from 'react'
import type { Job, Line, Run } from '../api'
import type { Proofs } from './proofs'

interface AdProps extends Proofs {
  job: Job
}

export const Ad = memo(function Ad({ job, quotes, shown, show }: AdProps) {
  const started = new Set<string>()

  const runOf = ({ text, proves = [] }: Run, index: number) => {
    if (!proves.length) return <Fragment key={index}>{text}</Fragment>
    const starts = proves.filter(quote => !started.has(quote))
    starts.forEach(quote => started.add(quote))
    return (
      <mark
        key={index}
        data-on={(shown !== null && proves.includes(shown)) || undefined}
        data-starts={starts.map(quote => quotes.indexOf(quote)).join(' ')}
        onClick={() => show(proves[0]!)}
      >
        {text}
      </mark>
    )
  }

  const blocks: ReactNode[] = []
  let items: ReactNode[] = []
  const closeList = () => {
    if (items.length) blocks.push(<ul key={`list-${blocks.length}`}>{items}</ul>)
    items = []
  }
  const add = ({ kind, runs }: Line, index: number) => {
    const text = runs.map(runOf)
    if (kind === 'item') return items.push(<li key={index}>{text}</li>)
    closeList()
    blocks.push(kind === 'heading' ? <h4 key={index}>{text}</h4> : <p key={index}>{text}</p>)
  }
  job.ad.forEach(add)
  closeList()
  return (
    <section className="ad" aria-label="The ad">
      {blocks.length ? blocks : <p>jobproof has no text of this ad.</p>}
    </section>
  )
})
