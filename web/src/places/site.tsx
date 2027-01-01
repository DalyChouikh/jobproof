import { useEffect, useState } from 'react'
import type { Field, Said, Work, WorkID } from '../api'
import { call, windowId } from '../connection'
import { useWork } from '../data'
import { useActions } from '../page'
import { Question } from '../ui/fields'
import { Busy, Turn, useTrouble } from '../ui/turn'

export const siteTitle = 'Search a site'

const askSite = (link: string): Field => ({
  ask: 'Which site?',
  hint: 'Paste the link of its list of jobs, of a search you made there, or of one job.',
  example: 'https://jobs.example.com/jobs',
  picked: [link],
})

const trySite = (link: string, offered: boolean) => call('trySite', { link, offered, window: windowId })

/** Without work that was started, it asks for the site first. */
function SiteSheet({ started }: { started?: Promise<WorkID> }) {
  const [asks, setAsks] = useState(!started)
  const [trying, setTrying] = useState<number>()
  const [typed, setTyped] = useState('')
  const { trouble, attempt } = useTrouble()
  const { closeSheet, say } = useActions()
  const work = useWork(({ id }) => id === trying)

  const follow = async (started: () => Promise<WorkID>) => {
    const trial = await attempt(started)
    setTrying(trial?.id)
    setAsks(!trial)
  }
  useEffect(() => {
    if (started) void follow(() => started)
  }, [])
  const start = (link: string) => {
    setTyped(link)
    void follow(() => trySite(link, false))
  }
  const finish = async (answer: () => Promise<Said>) => {
    const said = await attempt(answer)
    if (!said) return
    closeSheet()
    say(said)
  }
  const askAgain = () => {
    setTyped(work?.link ?? typed)
    setAsks(true)
  }

  if (asks || work?.state === 'stopped') {
    return (
      <Turn key="ask">
        <Question field={askSite(work?.link ?? typed)} trouble={trouble} onAnswer={([link]) => start(link!.trim())} />
      </Turn>
    )
  }
  if (!work || work.state === 'running') {
    return (
      <Turn key="busy">
        <Busy
          title="Finding out how to look for jobs there"
          about="I read what the site allows, find its list of jobs, and open a few of them to be sure."
          onStop={() => trying && void attempt(() => call('stop', { id: trying }))}
        />
      </Turn>
    )
  }
  const { trial, problem, next, link } = work
  const answer = (value: string) => {
    if (value === 'no') closeSheet()
    else if (value === 'link') askAgain()
    else if (value === 'never') void finish(() => call('neverAsk', { link: link! }))
    else void finish(() => call('addSite', { work: work.id, kind: value }))
  }
  return (
    <Turn key="result">
      <p>{trial?.says ?? problem}</p>
      {trial && trial.read.length > 0 && (
        <ul className="facts">
          {trial.read.map(({ title, company, location }, index) => (
            <li key={index}>
              <b>{title}</b>
              <span>{[company, location].filter(Boolean).join(', ')}</span>
            </li>
          ))}
        </ul>
      )}
      {trial?.caution && <p className="soft">{trial.caution}</p>}
      {next && <Question field={next} trouble={trouble} onAnswer={([value]) => answer(value!)} />}
    </Turn>
  )
}

export function useSiteSheet() {
  const { openSheet } = useActions()
  return (link: string, offered = false) => openSheet(siteTitle, <SiteSheet started={trySite(link, offered)} />)
}

export function useAddSite() {
  const { openSheet } = useActions()
  return (button: Element) => openSheet(siteTitle, <SiteSheet />, button)
}

export function useShowTrial() {
  const { openSheet } = useActions()
  return ({ id }: Work) => openSheet(siteTitle, <SiteSheet started={Promise.resolve({ id })} />)
}
