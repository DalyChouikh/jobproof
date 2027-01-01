import type { Job } from '../api'
import { useDecide } from '../jobs/decide'
import { useAskStatus } from '../jobs/status'
import { Icon } from '../ui/icon'
import { useVisit } from '../ui/link'
import { Action } from '../ui/parts'

export function JobActions({ job, onNext }: { job: Job; onNext: () => void }) {
  const decide = useDecide()
  const askStatus = useAskStatus()
  const visit = useVisit()
  const skip = async () => {
    if (await decide([job], 'Skipped')) onNext()
  }
  return (
    <div className="tools">
      {job.links[0] && (
        <Action primary onClick={() => visit(job.links[0]!)}>
          Open the ad
        </Action>
      )}
      <Action aria-haspopup="dialog" onClick={event => askStatus([job], event.currentTarget)}>
        {job.status ?? 'Set status'}
        <Icon name="down" size={16} />
      </Action>
      {!job.id && <Action onClick={skip}>Skip</Action>}
    </div>
  )
}
