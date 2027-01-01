import type { Listed } from '../api'
import { go, useRoute } from '../route'
import { Mark, verdicts } from '../ui/marks'
import { Action } from '../ui/parts'
import { useDecide } from './decide'
import { aboutJob, keyOf, routeTo } from './lists'

export function Lead({ job }: { job: Listed }) {
  const { tab } = useRoute()
  const decide = useDecide()
  return (
    <section className="lead" data-key={keyOf(job)}>
      <div>
        <h2>{job.title}</h2>
        <p>{aboutJob(job)}</p>
      </div>
      {job.reason?.quote && (
        <p className="quote">
          <mark data-on>{job.reason.quote}</mark>
        </p>
      )}
      <footer>
        <p className="answer">
          <Mark of={job.verdict!} />
          <span>
            <b>{verdicts[job.verdict!].long}.</b> {job.catch ?? job.reason?.why}
          </span>
        </p>
        <div className="tools">
          <Action onClick={() => decide([job], 'To apply')}>Save</Action>
          <Action primary onClick={() => go(routeTo(tab, job))}>
            See why
          </Action>
        </div>
      </footer>
    </section>
  )
}
