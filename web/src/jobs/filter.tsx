import { byValues, levelValues, type By, type Level } from '../api'
import { call } from '../connection'
import { refresh } from '../data'
import { useActions, useView } from '../page'
import { Mark, verdicts } from '../ui/marks'
import { Action, Glide, Segments, Tick } from '../ui/parts'
import { useList } from './lists'

const orders: Record<By, string> = { best: 'Best match', newest: 'Newest', score: 'Score' }
const orderChoices = byValues.map(value => ({ value, label: orders[value] }))

export function useFilterCount(): number {
  const { levels } = useView()
  const { order } = useList()
  return Number(!!order && order !== 'best') + Number(levels.length < levelValues.length)
}

export function FilterSheet({ verdictsToo }: { verdictsToo: boolean }) {
  const { levels } = useView()
  const { setLevels, closeSheet, attempt } = useActions()
  const { order = 'best', jobs } = useList()

  const sort = async (next: By) => {
    await attempt(call('saveOrder', { order: next }))
    refresh('found', 'jobs')
  }
  const toggle = (level: Level) =>
    setLevels(levels.includes(level) ? levels.filter(other => other !== level) : [...levels, level])
  const reset = () => {
    setLevels(levelValues)
    if (order !== 'best') void sort('best')
  }
  return (
    <>
      <Segments name="Sort" choices={orderChoices} value={order} onPick={sort} />
      {verdictsToo && (
        <ul className="options glides">
          <Glide />
          {levelValues.map(level => (
            <li key={level}>
              <label>
                <Mark of={level} />
                <span className="words">{verdicts[level].short}</span>
                <input type="checkbox" checked={levels.includes(level)} onChange={() => toggle(level)} />
                <Tick on={levels.includes(level)} />
              </label>
            </li>
          ))}
        </ul>
      )}
      <div className="ends">
        <Action onClick={reset}>Reset</Action>
        <Action primary onClick={closeSheet}>
          Show {jobs.length} jobs
        </Action>
      </div>
    </>
  )
}
