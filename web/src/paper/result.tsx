import type { Job } from '../api'
import { Mark, verdicts } from '../ui/marks'
import { JobActions } from './actions'
import { Checks } from './checks'
import { FullCheck } from './full'
import type { Proofs } from './proofs'

interface ResultProps {
  job: Job
  proofs: Proofs
  onScore: () => void
  onNext: () => void
}

/** The answer, and everything that it stands on. */
export const Result = ({ job, proofs, onScore, onNext }: ResultProps) => (
  <div className="result">
    <div className="grade">
      <Mark key={job.link} of={job.verdict ?? 'dot'} big />
      <h3>{job.verdict ? verdicts[job.verdict].long : 'Not checked yet'}</h3>
      {job.verdict && (
        <button type="button" className="score" aria-label={`Score ${job.score} of 100`} onClick={onScore}>
          <b>{job.score}</b>
          <span>/100</span>
        </button>
      )}
    </div>
    <JobActions job={job} onNext={onNext} />
    {job.warnings.map(text => (
      <p key={text} className="trouble">
        {text}
      </p>
    ))}
    <FullCheck job={job} />
    <Checks job={job} proofs={proofs} />
  </div>
)
