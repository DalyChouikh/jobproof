import { useSyncExternalStore } from 'react'
import { makingValues, openingValues, type Making, type Opening } from './api'

const tabs = ['search', 'mine', 'profile'] as const
export type Tab = (typeof tabs)[number]

export interface Route {
  tab: Tab
  job?: number
  lead?: string
  setup?: Opening
  /** What is being prepared for the job, or a text that is there already. */
  make?: Making
  text?: number
}

function read(hash: string): Route {
  const [path, query] = hash.replace(/^#\//, '').split('?')
  const more = new URLSearchParams(query)
  return {
    tab: tabs.find(tab => tab === path) ?? 'search',
    job: Number(more.get('job')) || undefined,
    lead: more.get('lead') ?? undefined,
    setup: openingValues.find(part => part && part === more.get('setup')),
    make: makingValues.find(making => making === more.get('make')),
    text: Number(more.get('text')) || undefined,
  }
}

function write({ tab, ...rest }: Route): string {
  const given = Object.entries(rest).filter(([, value]) => value)
  const more = new URLSearchParams(given.map(([name, value]) => [name, String(value)]))
  return `#/${tab}${more.size ? `?${more}` : ''}`
}

const changed = new EventTarget()
let route = read(location.hash)
addEventListener('popstate', () => {
  route = read(location.hash)
  changed.dispatchEvent(new Event('change'))
})

/** Something lies over the lists: a job, or the setup. */
export const isOpen = (at: Route) => at.job !== undefined || at.lead !== undefined || at.setup !== undefined

/** Something lies over the job. */
export const isInside = ({ job, make, text }: Route) => !!job && (make !== undefined || text !== undefined)

const depth = (at: Route) => Number(isOpen(at)) + Number(isInside(at))

/** The browser's own back button goes one level up, and not through everything seen on this one. */
export function go(next: Route): void {
  const deeper = depth(next) - depth(route)
  const here = write(route)
  const there = write(next)
  if (deeper < 0 && history.state === there) return history.back()
  route = next
  if (deeper > 0) history.pushState(here, '', there)
  else if (depth(next)) history.replaceState(history.state, '', there)
  else history.pushState(null, '', there)
  changed.dispatchEvent(new Event('change'))
}

const watch = (tell: () => void) => {
  changed.addEventListener('change', tell)
  return () => changed.removeEventListener('change', tell)
}

export const routeNow = () => route

export const useRoute = (): Route => useSyncExternalStore(watch, routeNow)
