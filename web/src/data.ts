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
  /** How many changes the user already sees, but jobproof hasn't saved yet. */
  unsaved: number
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
    unsaved: 0,
    watchers: new Set(),
    load() {
      if (entry.unsaved) return
      const turn = ++newest
      const finish = (data: Partial<Data<unknown>>) => {
        if (turn !== newest || entry.unsaved) return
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

/** Shows a change at once, and what jobproof really has when all of them are saved. */
export async function change<M extends Read, T>(
  name: M,
  how: (value: Methods[M][1]) => Methods[M][1],
  save: Promise<T>,
): Promise<T> {
  const entry = entryOf(name, {})
  if (entry.data.value !== undefined) {
    entry.data = { ...entry.data, value: how(entry.data.value as Methods[M][1]) }
    entry.watchers.forEach(tell => tell())
  }
  entry.unsaved++
  try {
    return await save
  } finally {
    entry.unsaved--
    entry.load()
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
