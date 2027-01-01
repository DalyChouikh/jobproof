import { useMemo } from 'react'
import { levelValues, statusValues, type Level, type Listed, type Status } from '../api'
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

export interface Shelf {
  title: string
  level?: Level
  jobs: Listed[]
}

export interface Filter {
  levels: readonly Level[]
  statuses: readonly Status[]
  words: string
}

const everything: Filter = { levels: levelValues, statuses: statusValues, words: '' }

export function useFilter() {
  const { tab } = useRoute()
  const { filters } = useView()
  const { setFilters } = useActions()
  const filter = filters[tab] ?? everything
  return {
    filter,
    filtered: Object.entries(everything).some(([part, all]) => filter[part as keyof Filter].length !== all.length),
    change: (part: Partial<Filter>) => setFilters(all => ({ ...all, [tab]: { ...everything, ...all[tab], ...part } })),
    reset: () => setFilters(all => ({ ...all, [tab]: everything })),
  }
}

export const jobsIn = (count: number) => `${count} ${count === 1 ? 'job' : 'jobs'}`

export const aboutJobs = (jobs: Listed[]) => (jobs.length === 1 ? jobs[0]!.title : jobsIn(jobs.length))

const accents = /\p{M}/gu
const plain = (text: string) => text.normalize('NFD').replace(accents, '').toLowerCase()

function fitting(jobs: Listed[], { levels, words }: Filter): Listed[] {
  const wanted = plain(words).split(/\s+/)
  const anyLevel = levels.length === levelValues.length
  return jobs.filter(job => {
    if (!anyLevel && !levels.includes(job.verdict!)) return false
    const text = plain(`${job.title} ${job.company} ${job.location}`)
    return wanted.every(word => text.includes(word))
  })
}

function shelvesOf(tab: Tab, all: Listed[], filter: Filter): Shelf[] {
  const jobs = fitting(all, filter)
  const shelves: Shelf[] =
    tab === 'mine'
      ? statusValues
          .filter(status => filter.statuses.includes(status))
          .map(status => ({ title: status, jobs: jobs.filter(job => job.status === status) }))
      : levelValues.map(level => ({
          title: verdicts[level].long,
          level,
          jobs: jobs.filter(job => job.verdict === level),
        }))
  return shelves.filter(shelf => shelf.jobs.length > 0)
}

export function useList() {
  const { tab } = useRoute()
  const { filter } = useFilter()
  const { value, problem, loading } = useData(tab === 'mine' ? 'jobs' : 'found', {})
  const all = value?.jobs
  const shelves = useMemo(() => shelvesOf(tab, all ?? [], filter), [tab, all, filter])
  const jobs = useMemo(() => shelves.flatMap(shelf => shelf.jobs), [shelves])
  return { all, shelves, jobs, order: value?.order, problem, loading }
}
