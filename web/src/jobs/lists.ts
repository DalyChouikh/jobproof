import { useMemo } from 'react'
import { levelValues, statusValues, type Facet, type Level, type Listed, type Status } from '../api'
import { useData } from '../data'
import { useActions, useView } from '../page'
import { useRoute, type Route, type Tab } from '../route'
import { verdicts } from '../ui/marks'

/** A job that a search found has no number yet, so its link names it. */
export const keyOf = (job: { id?: number; link?: string }) => (job.id ? String(job.id) : (job.link ?? ''))

export const keyOfRoute = ({ job, lead }: Route) => keyOf({ id: job, link: lead })

export const routeTo = (tab: Tab, { id, link }: Listed): Route => (id ? { tab, job: id } : { tab, lead: link })

export const whereOf = ({ company, location }: Listed) => [company, location].filter(Boolean).join(', ')

export const nameOfJob = (job: Listed) => [job.title, whereOf(job)].filter(Boolean).join(', ')

const calendarWord = /^(today|yesterday)/

export const aboutJob = (job: Listed) =>
  [whereOf(job), job.age?.replace(calendarWord, 'Posted $1')].filter(Boolean).join('. ')

/** The jobs with one verdict, or in my jobs with one status. */
export interface Shelf {
  name: Level | Status
  title: string
  jobs: Listed[]
}

export interface Filter {
  /** The shelf on the screen. Without a name it's the first one with a job. */
  shelf?: Shelf['name']
  picked: readonly string[]
  words: string
  page: number
}

const everything: Filter = { picked: [], words: '', page: 0 }

export function useFilter() {
  const { tab } = useRoute()
  const { filters } = useView()
  const { setFilters } = useActions()
  return {
    filter: filters[tab] ?? everything,
    /** Another list begins at its first page. */
    change: (part: Partial<Filter>) =>
      setFilters(all => ({ ...all, [tab]: { ...everything, ...all[tab], page: 0, ...part } })),
    reset: () => setFilters(all => ({ ...all, [tab]: everything })),
  }
}

export const jobsIn = (count: number) => `${count} ${count === 1 ? 'job' : 'jobs'}`

export const aboutJobs = (jobs: Listed[]) => (jobs.length === 1 ? jobs[0]!.title : jobsIn(jobs.length))

const accents = /\p{M}/gu
const plain = (text: string) => text.normalize('NFD').replace(accents, '').toLowerCase()

/** A job needs one of the picked tags in each of their groups, and every word. */
function fitting(jobs: Listed[], facets: Facet[], { picked, words }: Filter): Listed[] {
  const wanted = plain(words).split(/\s+/)
  const groups = Map.groupBy(
    facets.filter(({ tag }) => picked.includes(tag)),
    ({ group }) => group,
  )
  return jobs.filter(job => {
    const text = plain(`${job.title} ${job.company} ${job.location}`)
    return (
      wanted.every(word => text.includes(word)) &&
      [...groups.values()].every(facets => facets.some(({ tag }) => job.tags.includes(tag)))
    )
  })
}

function shelvesOf(tab: Tab, all: Listed[], jobs: Listed[]): Shelf[] {
  if (tab === 'mine') {
    return statusValues
      .filter(name => all.some(job => job.status === name))
      .map(name => ({ name, title: name, jobs: jobs.filter(job => job.status === name) }))
  }
  return levelValues.map(name => ({
    name,
    title: verdicts[name].short,
    jobs: jobs.filter(job => job.verdict === name),
  }))
}

const none: never[] = []

export function useList() {
  const { tab } = useRoute()
  const { filter } = useFilter()
  const { value, problem, loading } = useData(tab === 'mine' ? 'jobs' : 'found', {})
  const all = value?.jobs
  const facets = value?.facets ?? none
  const jobs = useMemo(() => fitting(all ?? none, facets, filter), [all, facets, filter])
  const shelves = useMemo(() => shelvesOf(tab, all ?? none, jobs), [tab, all, jobs])
  const filled = shelves.filter(shelf => shelf.jobs.length > 0)
  const shelf = filled.find(({ name }) => name === filter.shelf) ?? filled[0]
  return { all, facets, shelves, shelf, jobs, order: value?.order, problem, loading }
}
