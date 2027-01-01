import type { ReactNode } from 'react'
import { byValues, levelValues, statusValues, type By } from '../api'
import { call } from '../connection'
import { refresh } from '../data'
import { useActions } from '../page'
import { useRoute } from '../route'
import { Mark, verdicts } from '../ui/marks'
import { Action, Glide, Segments, Tick } from '../ui/parts'
import { jobsIn, useFilter, useList } from './lists'

const orders: Record<By, string> = { best: 'Best match', newest: 'Newest', score: 'Score' }
const orderChoices = byValues.map(value => ({ value, label: orders[value] }))

export function useFilterCount(): number {
  const { levels, statuses } = useFilter().filter
  const { order } = useList()
  const changed = [
    !!order && order !== 'best',
    levels.length < levelValues.length,
    statuses.length < statusValues.length,
  ]
  return changed.filter(Boolean).length
}

const toggled = <T,>(all: readonly T[], one: T) =>
  all.includes(one) ? all.filter(other => other !== one) : [...all, one]

interface BoxesProps<T extends string> {
  name: string
  of: readonly T[]
  on: readonly T[]
  onChange: (on: readonly T[]) => void
  children: (value: T) => ReactNode
}

function Boxes<T extends string>({ name, of, on, onChange, children }: BoxesProps<T>) {
  return (
    <ul className="options glides" aria-label={name}>
      <Glide />
      {of.map(value => (
        <li key={value}>
          <label>
            {children(value)}
            <input type="checkbox" checked={on.includes(value)} onChange={() => onChange(toggled(on, value))} />
            <Tick on={on.includes(value)} />
          </label>
        </li>
      ))}
    </ul>
  )
}

export function FilterSheet() {
  const { tab } = useRoute()
  const { filter, change, reset } = useFilter()
  const { closeSheet, attempt } = useActions()
  const { order = 'best', jobs, all } = useList()

  const sort = async (next: By) => {
    await attempt(call('saveOrder', { order: next }))
    refresh('found', 'jobs')
  }
  const showAll = () => {
    reset()
    if (order !== 'best') void sort('best')
  }
  const used = statusValues.filter(status => all?.some(job => job.status === status))
  return (
    <>
      <Segments name="Sort" choices={orderChoices} value={order} onPick={sort} />
      <Boxes name="Verdict" of={levelValues} on={filter.levels} onChange={levels => change({ levels })}>
        {level => (
          <>
            <Mark of={level} />
            <span className="words">{verdicts[level].short}</span>
          </>
        )}
      </Boxes>
      {tab === 'mine' && used.length > 1 && (
        <Boxes name="Status" of={used} on={filter.statuses} onChange={statuses => change({ statuses })}>
          {status => <span className="words">{status}</span>}
        </Boxes>
      )}
      <div className="ends">
        <Action onClick={showAll}>Reset</Action>
        <Action primary onClick={closeSheet}>
          Show {jobsIn(jobs.length)}
        </Action>
      </div>
    </>
  )
}
