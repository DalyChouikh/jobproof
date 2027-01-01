import type { Job } from '../api'
import { useDecide } from '../jobs/decide'
import { useAskStatus } from '../jobs/status'
import { Icon } from '../ui/icon'
import { useVisit } from '../ui/link'
import { Action, GlassAction } from '../ui/parts'

interface JobActionsProps {
  job: Job
  glass?: boolean
  onNext?: () => void
}

export function JobActions({ job, glass, onNext }: JobActionsProps) {
  const decide = useDecide()
  const askStatus = useAskStatus()
  const visit = useVisit()
  const Button = glass ? GlassAction : Action
  const skip = async () => {
    if (await decide([job], 'Skipped')) onNext?.()
  }
  return (
    <div className="tools">
      {!job.id && <Button onClick={skip}>Skip</Button>}
      <Button aria-haspopup="dialog" onClick={event => askStatus([job], event.currentTarget)}>
        {job.status ?? 'Set status'}
        <Icon name="down" size={16} />
      </Button>
      {job.links[0] && (
        <Button primary onClick={() => visit(job.links[0]!)}>
          Open the ad
        </Button>
      )}
    </div>
  )
}
