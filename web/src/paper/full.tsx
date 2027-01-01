import type { Job, Work } from '../api'
import { call, windowId } from '../connection'
import { useData, useWork } from '../data'
import { useActions } from '../page'
import { useChange } from '../profile/change'
import { Action } from '../ui/parts'
import { Busy, Trouble } from '../ui/turn'

/** What the user can do when the quick check isn't enough, or isn't new any more. */
export function FullCheck({ job: { id, link, aiHelps, checked } }: { job: Job }) {
  const { attempt } = useActions()
  const { value: start } = useData('start', {})
  const change = useChange()
  const isThis = (work: Work) => (id ? work.job === id : work.link === link)
  const reading = useWork(work => work.kind === 'read' && isThis(work))
  const checking = useWork(work => work.kind === 'check' && work.link === link)

  const stop = (work: Work) => void attempt(call('stop', { id: work.id }))
  if (reading?.state === 'running') {
    return (
      <Busy
        title={`${reading.by} ${reading.waits ? 'reads this ad next' : 'is reading the ad'}`}
        about="This is the quick check meanwhile."
        onStop={() => stop(reading)}
      />
    )
  }
  if (checking?.state === 'running') return <Busy title="Reading the page again" onStop={() => stop(checking)} />

  const read = () => void attempt(call('read', { id, link, window: windowId }))
  const chooseFirst = (button: Element) =>
    change({
      id: 'ai',
      title: 'Full check with AI',
      button,
      then: async () => (await attempt(call('start', {})))?.ai && read(),
    })
  const again = () => void attempt(call('check', { link, window: windowId }))
  const canCheck = !!id && !!link
  if (!aiHelps && !canCheck) return null
  return (
    <div className="full">
      {aiHelps && reading?.state === 'failed' && <Trouble text={reading.problem} />}
      <div className="tools">
        {aiHelps && (
          <Action onClick={event => (start?.ai ? read() : void chooseFirst(event.currentTarget))}>
            {id ? 'Full check with AI' : 'Save and check with AI'}
          </Action>
        )}
        {canCheck && <Action onClick={again}>{checked ? 'Check again' : 'Check now'}</Action>}
      </div>
    </div>
  )
}
