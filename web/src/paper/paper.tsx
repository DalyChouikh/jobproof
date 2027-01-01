import { motion, useReducedMotion, type Variants } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import type { Job, Listed } from '../api'
import { useData } from '../data'
import { aboutJob, keyOf, keyOfRoute, routeTo, useList } from '../jobs/lists'
import { useView } from '../page'
import { go, type Route } from '../route'
import { calm, Glass, GlassAction, Action, Glide, useNarrow } from '../ui/parts'
import { useKeys } from '../ui/keys'
import { JobActions } from './actions'
import { Ad } from './ad'
import { Margin } from './checks'
import { Foot } from './foot'
import { More, partsOf, type Part } from './more'
import { useProofs } from './proofs'

const whole = 'inset(0px 0px 0px 0px round 0px)'

const rowOf = (key: string) => document.querySelector<HTMLElement>(`.home [data-key="${CSS.escape(key)}"]`)

function outlineOf(key: string): string {
  const row = rowOf(key)
  const box = row?.getBoundingClientRect()
  if (!row || !box?.width || box.bottom < 0 || box.top > innerHeight) return whole
  const sides = [box.top, innerWidth - box.right, innerHeight - box.bottom, box.left]
  return `inset(${sides.map(side => `${Math.max(0, side)}px`).join(' ')} round ${getComputedStyle(row).borderRadius})`
}

const grows: Variants = {
  row: (key: string) => ({ opacity: 0, clipPath: outlineOf(key) }),
  page: { opacity: 1, clipPath: whole, transition: { ...calm, opacity: { duration: 0.1 } } },
  back: (key: string) => ({
    opacity: 0,
    clipPath: outlineOf(key),
    pointerEvents: 'none',
    transition: { ...calm, opacity: { duration: 0.15, delay: 0.15 } },
  }),
}
const fades: Variants = {
  row: { opacity: 0 },
  page: { opacity: 1 },
  back: { opacity: 0, pointerEvents: 'none' },
}

/** The job stays on the screen until the next one is there. */
function useJob(route: Route): { job?: Job; problem?: Error } {
  const saved = useData(route.job ? 'job' : 'lead', route.job ? { id: route.job } : { link: route.lead! })
  const last = useRef<Job>(undefined)
  if (saved.value) last.current = saved.value
  return { job: saved.value ?? last.current, problem: saved.problem }
}

function useNeighbours(key: string): { before?: Listed; after?: Listed } {
  const { jobs } = useList()
  const last = useRef(0)
  const found = jobs.findIndex(job => keyOf(job) === key)
  if (found >= 0) last.current = found
  const at = last.current
  return { before: jobs[at - 1], after: jobs[found < 0 ? at : at + 1] }
}

export function Paper({ route }: { route: Route }) {
  const { sheet } = useView()
  const narrow = useNarrow()
  const still = useReducedMotion()
  const scroller = useRef<HTMLDivElement>(null)
  const { job, problem } = useJob(route)
  const proofs = useProofs(job, scroller)
  const key = keyOfRoute(route)
  const { before, after } = useNeighbours(key)
  const [first] = useState(key)

  const close = () => go({ tab: route.tab })
  const taken = !!job && !!problem
  useEffect(() => {
    if (taken) go({ tab: route.tab })
  }, [taken, route.tab])
  const show = (next?: Listed) => (next ? go(routeTo(route.tab, next)) : undefined)
  useKeys(({ key }) => {
    if (sheet) return
    if (key === 'ArrowLeft') show(before)
    else if (key === 'ArrowRight') show(after)
    else if (key === 'Escape') {
      if (proofs.shown === null) close()
      else proofs.clear()
    }
  })

  const link = job?.link
  const { clear } = proofs
  useEffect(() => {
    clear()
    scroller.current?.scrollTo(0, 0)
    scroller.current?.focus({ preventScroll: true })
  }, [link, clear])
  useEffect(() => {
    if (job) document.title = `${job.title} – jobproof`
    return () => void (document.title = 'jobproof')
  }, [job])
  const current = useRef(key)
  useEffect(() => void (current.current = key), [key])
  useEffect(() => () => rowOf(current.current)?.focus({ preventScroll: true }), [])

  const parts = job ? partsOf(job, proofs) : []
  const jumps = parts.filter(part => part.jump)
  const jump = ({ id }: Part) =>
    scroller.current
      ?.querySelector(`[data-part="${id}"]`)
      ?.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' })
  return (
    <motion.main
      className="paper"
      custom={key}
      variants={still || !rowOf(first) ? fades : grows}
      initial="row"
      animate="page"
      exit="back"
    >
      <div className="scroll" ref={scroller} tabIndex={-1}>
        <div className="fade" />
        <div className="sides">
          <article className="page" key={link}>
            <header>
              <h2>{job?.title ?? (problem && 'This job can’t be shown')}</h2>
              <p>{job ? aboutJob(job) : problem?.message}</p>
            </header>
            {job && <Ad job={job} {...proofs} />}
          </article>
          {job && !narrow && <Margin job={job} proofs={proofs} parts={jumps} onJump={jump} />}
        </div>
        <More parts={parts} />
      </div>
      <div className="bar">
        <GlassAction icon="back" label="Back to the jobs" onClick={close} />
        <span className="space" />
        <Glass className="pair glides">
          <Glide />
          <Action flat icon="back" label="Job before" disabled={!before} onClick={() => show(before)} />
          <Action flat icon="next" label="Next job" disabled={!after} onClick={() => show(after)} />
        </Glass>
        {job && !narrow && <JobActions glass job={job} onNext={() => (after ? show(after) : close())} />}
      </div>
      {job && narrow && <Foot key={link} job={job} proofs={proofs} parts={jumps} onJump={jump} />}
    </motion.main>
  )
}
