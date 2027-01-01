import { useSyncExternalStore } from 'react'
import { openingValues, type Opening } from './api'

const tabs = ['search', 'mine', 'profile'] as const
export type Tab = (typeof tabs)[number]

export interface Route {
  tab: Tab
  job?: number
  lead?: string
  setup?: Opening
}

function read(hash: string): Route {
  const [path, query] = hash.replace(/^#\//, '').split('?')
  const more = new URLSearchParams(query)
  return {
    tab: tabs.find(tab => tab === path) ?? 'search',
    job: Number(more.get('job')) || undefined,
    lead: more.get('lead') ?? undefined,
    setup: openingValues.find(part => part && part === more.get('setup')),
  }
}

function write({ tab, job, lead, setup }: Route): string {
  const more = new URLSearchParams()
  if (job) more.set('job', String(job))
  if (lead) more.set('lead', lead)
  if (setup) more.set('setup', setup)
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

/** The browser's own back button returns from a job to the list, and not through every job seen. */
export function go(next: Route): void {
  const inside = isOpen(route)
  if (inside && !isOpen(next) && next.tab === route.tab && history.state === 'opened') return history.back()
  route = next
  if (inside && isOpen(next)) history.replaceState(history.state, '', write(next))
  else history.pushState(isOpen(next) ? 'opened' : null, '', write(next))
  changed.dispatchEvent(new Event('change'))
}

const watch = (tell: () => void) => {
  changed.addEventListener('change', tell)
  return () => changed.removeEventListener('change', tell)
}

export const routeNow = () => route

export const useRoute = (): Route => useSyncExternalStore(watch, routeNow)
