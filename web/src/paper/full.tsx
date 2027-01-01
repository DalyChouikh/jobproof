import type { Job, Work } from '../api'
import { AIChoice, whatItGets } from '../ai/choice'
import { call, windowId } from '../connection'
import { useData, useWork } from '../data'
import { useActions } from '../page'
import { Action } from '../ui/parts'
import { Busy, Trouble } from '../ui/turn'

/** What the user can do when the quick check isn't enough, or isn't new any more. */
export function FullCheck({ job: { id, link, aiHelps, checked, readBy } }: { job: Job }) {
  const { attempt, openSheet, closeSheet } = useActions()
  const { value: start } = useData('start', {})
  const isThis = (work: Work) => (id ? work.job === id : work.link === link)
  const reading = useWork(work => work.kind === 'read' && isThis(work))
  const checking = useWork(work => work.kind === 'check' && work.link === link)

  const stop = (work: Work) => void attempt(call('stop', { id: work.id }))
  if (reading?.state === 'running') {
    return (
      <Busy
        title={`${reading.by} ${reading.waits ? 'reads this ad next' : 'is reading the ad'}`}
        onStop={() => stop(reading)}
      />
    )
  }
  if (checking?.state === 'running') return <Busy title="Reading the page again" onStop={() => stop(checking)} />

  const read = () => void attempt(call('read', { id, link, window: windowId }))
  const chooseFirst = () =>
    openSheet(
      'Full check with AI',
      <AIChoice
        needed
        ends={use => (
          <Action
            primary
            disabled={!use}
            onClick={() => {
              closeSheet()
              read()
            }}
          >
            Check this job
          </Action>
        )}
      >
        <p>{whatItGets}</p>
      </AIChoice>,
    )
  const again = () => void attempt(call('check', { link, window: windowId }))
  const canCheck = !!id && !!link
  return (
    <>
      {aiHelps && reading?.state === 'failed' && <Trouble text={reading.problem} />}
      <div className="full">
        {checked && <span>{readBy ? `Full check by ${readBy}` : 'Quick check'}</span>}
        {aiHelps && (
          <Action flat onClick={() => (start?.ai ? read() : chooseFirst())}>
            {id ? 'Full check with AI' : 'Save and check with AI'}
          </Action>
        )}
        {canCheck && (
          <Action flat onClick={again}>
            {checked ? 'Check again' : 'Check now'}
          </Action>
        )}
      </div>
    </>
  )
}
