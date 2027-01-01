import { AnimatePresence, motion } from 'motion/react'
import { useCallback, useMemo, useRef, type KeyboardEvent } from 'react'
import { levelValues, type Level, type Listed } from '../api'
import { useActions, useView } from '../page'
import { go, isOpen, useRoute } from '../route'
import { useKeys } from '../ui/keys'
import { Mark } from '../ui/marks'
import { Pager } from '../ui/pager'
import { Glide, Segments } from '../ui/parts'
import { useDecide } from './decide'
import { QuickFilter } from './filter'
import { Finder } from './finder'
import { Lead } from './lead'
import { keyOf, routeTo, useFilter, useList, type Shelf } from './lists'
import { Row, type RowActions } from './row'
import { useAskStatus } from './status'

const perPage = 10

const isLevel = (name: Shelf['name']): name is Level => (levelValues as readonly string[]).includes(name)

function moveFocus(event: KeyboardEvent<HTMLElement>): void {
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
  if (!step) return
  event.preventDefault()
  const faces = [...event.currentTarget.querySelectorAll<HTMLElement>('.face')]
  faces[faces.indexOf(document.activeElement as HTMLElement) + step]?.focus()
}

function useRowActions(): RowActions {
  const { tab } = useRoute()
  const { setPicks } = useActions()
  const decide = useDecide()
  const onStatus = useAskStatus()
  const onOpen = useCallback((job: Listed) => go(routeTo(tab, job)), [tab])
  const onSkip = useCallback((job: Listed) => void decide([job], 'Skipped'), [decide])
  const onPick = useCallback(
    (job: Listed) => {
      const key = keyOf(job)
      setPicks(picks => (picks?.includes(key) ? picks.filter(pick => pick !== key) : [...(picks ?? []), key]))
    },
    [setPicks],
  )
  return useMemo(() => ({ onOpen, onPick, onStatus, onSkip }), [onOpen, onPick, onStatus, onSkip])
}

function Shelf({ name, jobs }: Shelf) {
  const { picks, sheet } = useView()
  const { filter, change } = useFilter()
  const actions = useRowActions()
  const open = isOpen(useRoute())
  const box = useRef<HTMLDivElement>(null)

  const best = name === 'can_apply' && !picks ? (jobs.find(job => !job.catch) ?? jobs[0]) : undefined
  const rest = best ? jobs.filter(job => job !== best) : jobs
  const pages = Math.ceil(rest.length / perPage)
  const page = Math.min(filter.page, Math.max(0, pages - 1))
  const turn = (page: number) => {
    change({ page })
    box.current?.scrollIntoView({ block: 'start' })
  }
  const free = !open && !sheet
  useKeys({
    ArrowLeft: free && page > 0 && (() => turn(page - 1)),
    ArrowRight: free && page < pages - 1 && (() => turn(page + 1)),
  })
  return (
    <div ref={box} className="shelf" onKeyDown={moveFocus}>
      {best && !page && <Lead job={best} />}
      <motion.ul
        key={`${name} ${page}`}
        className="list glides"
        initial={{ opacity: 0 }}
        animate={{ opacity: 1, transition: { duration: 0.15 } }}
      >
        <Glide />
        <AnimatePresence initial={false}>
          {rest.slice(page * perPage, (page + 1) * perPage).map(job => (
            <Row key={keyOf(job)} job={job} mixed={!isLevel(name)} picked={picks?.includes(keyOf(job))} {...actions} />
          ))}
        </AnimatePresence>
      </motion.ul>
      <Pager page={page} pages={pages} onTurn={turn} />
    </div>
  )
}

const label = ({ name, title, jobs }: Shelf) => (
  <>
    {isLevel(name) && <Mark of={name} />}
    {title} <small>{jobs.length}</small>
  </>
)

export const Waiting = () => (
  <div className="waiting" role="status" aria-label="Loading">
    {Array.from({ length: perPage }, (_, nth) => (
      <i key={nth} />
    ))}
  </div>
)

export function Shelves() {
  const { shelves, shelf } = useList()
  const { change } = useFilter()
  return (
    <>
      <div className="heads">
        {shelf && (
          <Segments
            name="Show"
            choices={shelves.map(one => ({ value: one.name, label: label(one), off: !one.jobs.length }))}
            value={shelf.name}
            onPick={shelf => change({ shelf })}
          />
        )}
        <Finder />
      </div>
      <QuickFilter />
      {shelf && <Shelf key={shelf.name} {...shelf} />}
    </>
  )
}
