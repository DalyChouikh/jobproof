import type { Found } from '../api'
import { call } from '../connection'
import { useData, useWork } from '../data'
import { useActions } from '../page'
import { go } from '../route'
import { Action } from '../ui/parts'
import { useFilter, useList } from './lists'
import { Progress, SiteList } from './progress'
import { Shelves, Waiting } from './shelves'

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

export const foundWhen = (found: Found) => `Found ${since(found.oldestAnswer)}`

export function useFind() {
  const { attempt } = useActions()
  const work = useWork(({ kind }) => kind === 'search')
  return { running: work?.state === 'running' ? work : undefined, work, find: () => attempt(call('find', {})) }
}

const Missing = ({ found }: { found: Found }) => {
  const sites = found.sites.filter(site => site.whyMissing)
  if (!sites.length) return null
  return (
    <section className="missing">
      <h3>Not complete</h3>
      <SiteList sites={sites} />
    </section>
  )
}

export function Search() {
  const { reset } = useFilter()
  const { value: start } = useData('start', {})
  const { value: found, problem } = useData('found', {})
  const { all, jobs } = useList()
  const { running, work, find } = useFind()

  if (!start || found === undefined) {
    return problem ? <Empty title="That didn’t work" text={problem.message} /> : <Waiting />
  }
  if (!start.setupDone) {
    return (
      <Empty title="Your profile comes first" text="It takes a few minutes, and your resume answers most of it.">
        <Action primary onClick={() => go({ tab: 'search', setup: 'questions' })}>
          Answer the questions
        </Action>
      </Empty>
    )
  }
  return (
    <>
      {running && <Progress work={running} />}
      {!running && work?.state === 'failed' && <Empty title="The search didn’t work" text={work.problem ?? ''} />}
      {!!all?.length && <Shelves />}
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
      <Empty title="Find jobs that fit you">
        <Action primary icon="find" onClick={onFind}>
          Find jobs
        </Action>
      </Empty>
    )
  }
  if (found.jobs.length) return <NoneFits onShowAll={onShowAll} />
  return (
    <Empty title="Nothing new fits you right now" text={foundWhen(found)}>
      <Action icon="find" onClick={onFind}>
        Search again
      </Action>
    </Empty>
  )
}

export const NoneFits = ({ onShowAll }: { onShowAll: () => void }) => (
  <Empty title="No job fits">
    <Action onClick={onShowAll}>Show all jobs</Action>
  </Empty>
)

export function Empty({ title, text, children }: { title: string; text?: string; children?: React.ReactNode }) {
  return (
    <div className="empty">
      <h3>{title}</h3>
      {text && <p>{text}</p>}
      {children}
    </div>
  )
}
