import type { Job } from '../api'
import { Action, Glass, Glide } from '../ui/parts'
import { aboutQuote, type Proofs } from './proofs'

/** Goes from one proof to the next where the checks aren't beside the ad. */
export function Steps({ job, proofs: { quotes, shown, show } }: { job: Job; proofs: Proofs }) {
  const at = quotes.indexOf(shown!)
  return (
    <Glass className="steps glides" role="group" aria-label="Proof">
      <Glide />
      <Action flat icon="up" label="Proof before" disabled={at < 1} onClick={() => show(quotes[at - 1]!)} />
      <span aria-live="polite">
        <b>{aboutQuote(job, shown!)}</b> {at + 1} of {quotes.length}
      </span>
      <Action
        flat
        icon="down"
        label="Next proof"
        disabled={at >= quotes.length - 1}
        onClick={() => show(quotes[at + 1]!)}
      />
    </Glass>
  )
}
