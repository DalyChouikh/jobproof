import { byValues, groupValues, type By, type Facet, type Group } from '../api'
import { call } from '../connection'
import { refresh } from '../data'
import { useActions } from '../page'
import { useRoute } from '../route'
import { Chips } from '../ui/chips'
import { Action, Segments } from '../ui/parts'
import { jobsIn, useFilter, useList } from './lists'

const orders: Record<By, string> = { best: 'Best match', newest: 'Newest', score: 'Score' }
const orderChoices = byValues.map(value => ({ value, label: orders[value] }))

const titles: Record<Group, string> = {
  status: 'Status',
  country: 'Country',
  work: 'Work',
  posted: 'Posted',
  score: 'Score',
  site: 'Job site',
  wanted: 'Wishes',
}

/** Their tags hold each other, as a month holds a week, so two of them mean no more than one. */
const nested: readonly Group[] = ['posted', 'score']

const quickCountries = 5

export function usePick() {
  const { filter, change } = useFilter()
  const pick = ({ tag, group }: Facet) => {
    const others = filter.picked.filter(other => other !== tag)
    if (others.length < filter.picked.length) return change({ picked: others })
    const kept = nested.includes(group) ? others.filter(other => !other.startsWith(`${group}:`)) : others
    change({ picked: [...kept, tag] })
  }
  return { picked: filter.picked, pick, clear: () => change({ picked: [] }) }
}

export function useFilterCount(): number {
  const { order, facets } = useList()
  const { picked } = usePick()
  return facets.filter(({ tag }) => picked.includes(tag)).length + Number(!!order && order !== 'best')
}

/** The countries of the jobs, and whatever else narrows the list down now. */
export function QuickFilter() {
  const { facets } = useList()
  const { picked, pick, clear } = usePick()
  const countries = facets.filter(({ group }) => group === 'country').slice(0, quickCountries)
  const others = facets.filter(facet => picked.includes(facet.tag) && !countries.includes(facet))
  if (!countries.length && !others.length) return null
  return (
    <div className="quick">
      <Chips name="Country" facets={[...countries, ...others]} picked={picked} onPick={pick} />
      {picked.length > 0 && (
        <Action flat onClick={clear}>
          Clear
        </Action>
      )}
    </div>
  )
}

export function FilterSheet() {
  const { tab } = useRoute()
  const { reset } = useFilter()
  const { closeSheet, attempt } = useActions()
  const { order = 'best', jobs, facets } = useList()
  const { picked, pick } = usePick()

  const sort = async (next: By) => {
    await attempt(call('saveOrder', { order: next }))
    refresh('found', 'jobs')
  }
  const showAll = () => {
    reset()
    if (order !== 'best') void sort('best')
  }
  const groups = groupValues.filter(group => tab === 'search' || group !== 'status')
  return (
    <div className="turn">
      <Segments name="Sort" choices={orderChoices} value={order} onPick={sort} />
      <div className="body">
        {groups.map(group => {
          const own = facets.filter(facet => facet.group === group)
          return (
            own.length > 0 && (
              <section className="facet" key={group}>
                <b>{titles[group]}</b>
                <Chips name={titles[group]} facets={own} picked={picked} onPick={pick} />
              </section>
            )
          )
        })}
      </div>
      <div className="ends">
        <Action onClick={showAll}>Reset</Action>
        <Action primary onClick={closeSheet}>
          Show {jobsIn(jobs.length)}
        </Action>
      </div>
    </div>
  )
}
