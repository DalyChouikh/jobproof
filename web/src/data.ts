import { useCallback, useSyncExternalStore } from 'react'
import type { Methods, Work } from './api'
import { call } from './connection'

type Read = 'start' | 'found' | 'jobs' | 'job' | 'lead' | 'needs' | 'told' | 'places' | 'findings' | 'unread'

export interface Data<T> {
  value?: T
  problem?: Error
  loading: boolean
}

interface Entry {
  name: Read
  data: Data<unknown>
  load: () => void
  watchers: Set<() => void>
}

const entries = new Map<string, Entry>()
let works: Work[] = []
const workWatchers = new Set<() => void>()

function entryOf(name: Read, input: object): Entry {
  const key = name + JSON.stringify(input)
  const known = entries.get(key)
  if (known) return known
  let newest = 0
  const entry: Entry = {
    name,
    data: { loading: true },
    watchers: new Set(),
    load() {
      const turn = ++newest
      const finish = (data: Partial<Data<unknown>>) => {
        if (turn !== newest) return
        entry.data = { ...entry.data, problem: undefined, ...data, loading: false }
        entry.watchers.forEach(tell => tell())
      }
      entry.data = { ...entry.data, loading: true }
      call(name, input as never).then(
        value => finish({ value }),
        (problem: Error) => finish({ problem }),
      )
    },
  }
  entries.set(key, entry)
  entry.load()
  return entry
}

export function useData<M extends Read>(name: M, input: Methods[M][0]): Data<Methods[M][1]> {
  const key = JSON.stringify(input)
  const watch = useCallback(
    (tell: () => void) => {
      const { watchers } = entryOf(name, JSON.parse(key))
      watchers.add(tell)
      return () => void watchers.delete(tell)
    },
    [name, key],
  )
  return useSyncExternalStore(watch, () => entryOf(name, input).data) as Data<Methods[M][1]>
}

/** Without a name it's for everything. */
export function refresh(...names: Read[]): void {
  for (const [key, entry] of entries) {
    if (names.length && !names.includes(entry.name)) continue
    if (entry.watchers.size) entry.load()
    else entries.delete(key)
  }
}

export function hearWorks(news: Work[]): void {
  if (!news.length) return
  works = [...works.filter(work => !news.some(({ id }) => id === work.id)), ...news]
  workWatchers.forEach(tell => tell())
}

const watchWorks = (tell: () => void) => {
  workWatchers.add(tell)
  return () => void workWatchers.delete(tell)
}

export const useWorks = (): Work[] => useSyncExternalStore(watchWorks, () => works)

/** The newest work of this kind. */
export function useWork(is: (work: Work) => boolean): Work | undefined {
  return useSyncExternalStore(watchWorks, () => works.findLast(is))
}
