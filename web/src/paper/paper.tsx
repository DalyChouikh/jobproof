import { motion, useReducedMotion, type Variants } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import type { Job, Listed } from '../api'
import { useData } from '../data'
import { aboutJob, keyOf, keyOfRoute, routeTo, useList } from '../jobs/lists'
import { useView } from '../page'
import { go, isInside, type Route } from '../route'
import { calm, Glass, GlassAction, Action, Glide, useNarrow } from '../ui/parts'
import { useFocusBack } from '../ui/focus'
import { useKeys } from '../ui/keys'
import { useTitle } from '../ui/title'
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
  const { shelf } = useList()
  const last = useRef<{ shelf?: string; at: number }>({ at: 0 })
  const jobs = shelf?.jobs ?? []
  const found = jobs.findIndex(job => keyOf(job) === key)
  if (found >= 0) last.current = { shelf: shelf?.name, at: found }
  if (!shelf || last.current.shelf !== shelf.name) return {}
  const { at } = last.current
  return { before: jobs[at - 1], after: jobs[found < 0 ? at : at + 1] }
}

export function Paper({ route }: { route: Route }) {
  const { sheet } = useView()
  const narrow = useNarrow()
  const still = useReducedMotion()
  const paper = useRef<HTMLElement>(null)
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
  const onTop = !sheet && !isInside(route)
  useKeys({
    ArrowLeft: onTop && (() => show(before)),
    ArrowRight: onTop && (() => show(after)),
    Escape: onTop && (proofs.shown === null ? close : proofs.clear),
  })

  const link = job?.link
  const { clear } = proofs
  useEffect(() => {
    clear()
    scroller.current?.scrollTo(0, 0)
    scroller.current?.focus({ preventScroll: true })
  }, [link, clear])
  useTitle(job?.title)
  useFocusBack(paper, () => rowOf(key))

  const parts = job ? partsOf(job, proofs) : []
  const jumps = parts.filter(part => part.jump)
  const jump = ({ id }: Part) =>
    scroller.current
      ?.querySelector(`[data-part="${id}"]`)
      ?.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'start' })
  return (
    <motion.main
      ref={paper}
      className="paper"
      inert={isInside(route)}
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
