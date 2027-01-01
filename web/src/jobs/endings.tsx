import { useEffect, useEffectEvent, useRef } from 'react'
import type { Work } from '../api'
import { call, windowId } from '../connection'
import { useWorks } from '../data'
import { useActions, useView, type Note } from '../page'
import { siteTitle, useShowTrial, useSiteSheet } from '../places/site'
import { go, useRoute } from '../route'
import { checkTitle, useCheckSheet } from './check'

/** Tells how the work of this window ended, when the user isn't looking at it. */
export function Endings(): null {
  const works = useWorks()
  const route = useRoute()
  const { sheet } = useView()
  const { say, closeSheet, attempt } = useActions()
  const showCheck = useCheckSheet().show
  const showTrial = useShowTrial()
  const trySite = useSiteSheet()
  const told = useRef(new Set<number>())

  const isOpen = ({ job, link }: Work) => (route.job ? route.job === job : !!route.lead && route.lead === link)
  const openJob = ({ job }: Work) => go({ tab: route.tab, job })
  const withOpen = (work: Work): Note['actions'] => [{ label: 'Open', act: () => openJob(work) }]

  const offer = ({ newSite, link }: Work) =>
    say({
      text: `I don’t search ${newSite} yet.`,
      stays: true,
      actions: [
        { label: 'Search it too', act: () => trySite(link!, true) },
        {
          label: 'Never',
          act: () => void attempt(call('neverAsk', { link: link! })).then(said => said && say(said)),
        },
      ],
    })

  const checked = (work: Work) => {
    const { state, problem, title, newSite } = work
    const inSheet = sheet?.title === checkTitle
    if (state === 'done' && isOpen(work)) say({ text: 'Checked again.' })
    else if (state === 'done' && inSheet) {
      closeSheet()
      openJob(work)
      if (newSite) offer(work)
    } else if (state === 'done') say({ text: `Checked: ${title}`, actions: withOpen(work) })
    else if (!inSheet) {
      say({
        text: problem!,
        actions: work.next && [{ label: 'Go on', act: () => showCheck(work) }],
        stays: !!work.next,
      })
    }
  }
  const read = (work: Work) => {
    const { state, problem, by, title } = work
    if (state === 'failed') {
      if (!isOpen(work)) say({ text: `${title}: ${problem}`, actions: withOpen(work) })
    } else if (isOpen(work)) say({ text: `${by} read the ad, and the rules decided again.` })
    else say({ text: `${by} read ${title}.`, actions: withOpen(work) })
  }
  const tried = (work: Work) => {
    if (sheet?.title === siteTitle) return
    say({
      text: work.trial?.says ?? work.problem!,
      actions: [{ label: 'Go on', act: () => showTrial(work) }],
      stays: true,
    })
  }

  const prepared = (work: Work) => {
    const { job, make, text, title, problem, said } = work
    if (route.job === job && route.make === make) return
    const waits = make === 'resume' || make === 'files' || !!problem
    say({
      text: problem ? `${title}: ${problem}` : said!,
      actions: [{ label: 'Open', act: () => go({ tab: route.tab, job, text, make: waits ? make : undefined }) }],
      stays: true,
    })
  }

  const readResumes = ({ problem, said }: Work) => {
    if (route.setup === 'findings') return
    say({
      text: problem ?? said!,
      actions: [{ label: 'Open', act: () => go({ tab: route.tab, setup: 'findings' }) }],
      stays: true,
    })
  }

  const tell = useEffectEvent((work: Work) => {
    if (work.state === 'stopped') return
    if (work.kind === 'resumes') readResumes(work)
    if (work.kind === 'check') checked(work)
    else if (work.kind === 'read') read(work)
    else if (work.kind === 'try') tried(work)
    else if (work.kind === 'prepare') prepared(work)
  })
  useEffect(() => {
    for (const work of works) {
      if (work.window !== windowId || work.state === 'running' || told.current.has(work.id)) continue
      told.current.add(work.id)
      tell(work)
    }
  }, [works])
  return null
}
