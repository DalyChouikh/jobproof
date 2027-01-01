import { useMemo } from 'react'
import { levelValues, statusValues, type Level, type Listed } from '../api'
import { useData } from '../data'
import { useView } from '../page'
import { useRoute, type Route, type Tab } from '../route'
import { verdicts } from '../ui/marks'

/** A job that a search found has no number yet, so its link names it. */
export const keyOf = (job: { id?: number; link?: string }) => (job.id ? String(job.id) : (job.link ?? ''))

export const keyOfRoute = ({ job, lead }: Route) => keyOf({ id: job, link: lead })

export const routeTo = (tab: Tab, { id, link }: Listed): Route => (id ? { tab, job: id } : { tab, lead: link })

export const whereOf = ({ company, location }: Listed) => [company, location].filter(Boolean).join(', ')

const calendarWord = /^(today|yesterday)/

export const aboutJob = (job: Listed) =>
  [whereOf(job), job.age?.replace(calendarWord, 'Posted $1')].filter(Boolean).join('. ')

export interface Shelf {
  title: string
  level?: Level
  jobs: Listed[]
}

function shelvesOf(tab: Tab, jobs: Listed[], levels: readonly Level[]): Shelf[] {
  const all: Shelf[] =
    tab === 'mine'
      ? statusValues.map(status => ({ title: status, jobs: jobs.filter(job => job.status === status) }))
      : levelValues
          .filter(level => levels.includes(level))
          .map(level => ({ title: verdicts[level].long, level, jobs: jobs.filter(job => job.verdict === level) }))
  return all.filter(shelf => shelf.jobs.length > 0)
}

export function useList() {
  const { tab } = useRoute()
  const { levels } = useView()
  const { value, problem, loading } = useData(tab === 'mine' ? 'jobs' : 'found', {})
  const all = value?.jobs
  const shelves = useMemo(() => shelvesOf(tab, all ?? [], levels), [tab, all, levels])
  const jobs = useMemo(() => shelves.flatMap(shelf => shelf.jobs), [shelves])
  return { all, shelves, jobs, order: value?.order, problem, loading }
}
