import type { Found, Start } from '../api'
import { call } from '../connection'
import { useData, useWork } from '../data'
import { useActions, useView } from '../page'
import { go } from '../route'
import { Action } from '../ui/parts'
import { Lead } from './lead'
import { useFilter, useList } from './lists'
import { Progress, SiteList } from './progress'
import { Shelves } from './shelves'

const minute = 60_000
const steps = [
  [minute, 60, 'minute'],
  [60 * minute, 24, 'hour'],
  [24 * 60 * minute, Infinity, 'day'],
] as const
const ago = new Intl.RelativeTimeFormat('en', { numeric: 'auto' })

function since(at: string): string {
  const passed = Date.now() - Date.parse(at)
  const [length, , unit] = steps.find(([length, most]) => passed / length < most)!
  const count = Math.floor(passed / length)
  return count < 1 ? 'just now' : ago.format(-count, unit)
}

export const describe = (start?: Start) => start?.lookingFor.join('. ') ?? ''

export function summary(found: Found): string {
  const known = found.alreadyMine
  const mine = known ? ` ${known} more ${known === 1 ? 'is' : 'are'} already in your jobs.` : ''
  return `Found ${since(found.oldestAnswer)}.${mine}`
}

export function useFind() {
  const { attempt } = useActions()
  const work = useWork(({ kind }) => kind === 'search')
  return { running: work?.state === 'running' ? work : undefined, work, find: () => attempt(call('find', {})) }
}

const Missing = ({ found }: { found: Found }) => {
  const sites = found.sites.filter(site => site.whyMissing)
  if (!sites.length) return null
  return (
    <section className="shelf">
      <header>
        <h3>Not complete</h3>
      </header>
      <SiteList sites={sites} />
    </section>
  )
}

export function Search() {
  const { picks } = useView()
  const { reset } = useFilter()
  const { value: start } = useData('start', {})
  const { value: found, problem } = useData('found', {})
  const { shelves, jobs } = useList()
  const { running, work, find } = useFind()

  if (!start || found === undefined) {
    return problem ? <Empty title="That didn’t work" text={problem.message} /> : null
  }
  if (!start.setupDone) {
    return (
      <Empty
        title="Your profile comes first"
        text="I compare each ad with what you tell me about yourself. It takes a few minutes, and your resume answers most of it."
      >
        <Action primary onClick={() => go({ tab: 'search', setup: 'questions' })}>
          Answer the questions
        </Action>
      </Empty>
    )
  }
  const [first] = shelves
  const best =
    first?.level === 'can_apply' && !picks ? (first.jobs.find(job => !job.catch) ?? first.jobs[0]) : undefined
  const rest = best
    ? shelves.map(shelf => (shelf === first ? { ...shelf, jobs: shelf.jobs.filter(job => job !== best) } : shelf))
    : shelves
  return (
    <>
      {running && <Progress work={running} />}
      {!running && work?.state === 'failed' && <Empty title="The search didn’t work" text={work.problem ?? ''} />}
      {best && <Lead job={best} />}
      <Shelves shelves={rest.filter(shelf => shelf.jobs.length > 0)} />
      {!jobs.length && !running && <NothingHere found={found} onFind={find} onShowAll={reset} />}
      {found && !running && <Missing found={found} />}
    </>
  )
}

interface NothingProps {
  found: Found | null
  onFind: () => void
  onShowAll: () => void
}

function NothingHere({ found, onFind, onShowAll }: NothingProps) {
  if (!found) {
    return (
      <Empty title="Find jobs that fit you" text="I look on your job sites and check every ad against your profile.">
        <Action primary icon="find" onClick={onFind}>
          Find jobs
        </Action>
      </Empty>
    )
  }
  if (found.jobs.length) return <NoneFits onShowAll={onShowAll} />
  return (
    <Empty title="Nothing new fits you right now" text={summary(found)}>
      <Action icon="find" onClick={onFind}>
        Search again
      </Action>
    </Empty>
  )
}

export const NoneFits = ({ onShowAll }: { onShowAll: () => void }) => (
  <Empty title="No job fits" text="Nothing here matches what you chose.">
    <Action onClick={onShowAll}>Show all jobs</Action>
  </Empty>
)

export function Empty({ title, text, children }: { title: string; text: string; children?: React.ReactNode }) {
  return (
    <div className="empty">
      <h3>{title}</h3>
      <p>{text}</p>
      {children}
    </div>
  )
}
