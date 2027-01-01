import { useCallback } from 'react'
import { statusValues, type Listed, type Status } from '../api'
import { useActions } from '../page'
import { Icon } from '../ui/icon'
import { Glide } from '../ui/parts'
import { useDecide } from './decide'
import { aboutJobs } from './lists'

function StatusSheet({ now, onPick }: { now?: Status; onPick: (status: Status) => void }) {
  return (
    <div className="body">
      <ul className="options glides">
        <Glide />
        {statusValues.map(status => (
          <li key={status}>
            <button type="button" aria-pressed={status === now} onClick={() => onPick(status)}>
              <span className="words">{status}</span>
              {status === now && <Icon name="check" />}
            </button>
          </li>
        ))}
      </ul>
    </div>
  )
}

export function useAskStatus() {
  const { openSheet, closeSheet } = useActions()
  const decide = useDecide()
  return useCallback(
    (jobs: Listed[], button: Element) => {
      const pick = (status: Status) => {
        closeSheet()
        void decide(jobs, status)
      }
      const one = jobs.length === 1
      openSheet(
        one ? 'Status' : `Status of ${aboutJobs(jobs)}`,
        <StatusSheet now={one ? jobs[0]!.status : undefined} onPick={pick} />,
        button,
      )
    },
    [openSheet, closeSheet, decide],
  )
}
