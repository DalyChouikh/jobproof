import { AnimatePresence } from 'motion/react'
import { useCallback, useMemo, useState, type KeyboardEvent } from 'react'
import type { Listed } from '../api'
import { useActions, useView } from '../page'
import { go, useRoute } from '../route'
import { Mark } from '../ui/marks'
import { Action, Glide } from '../ui/parts'
import { useDecide } from './decide'
import { keyOf, routeTo, type Shelf } from './lists'
import { Row, type RowActions } from './row'
import { useAskStatus } from './status'

const shortList = 5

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

function ShelfOfJobs({ shelf, actions, closed }: { shelf: Shelf; actions: RowActions; closed: boolean }) {
  const { picks } = useView()
  const [all, setAll] = useState(false)
  const { title, level, jobs } = shelf
  const limit = closed ? 0 : shortList
  const shown = all ? jobs : jobs.slice(0, limit)
  return (
    <section className="shelf">
      <header>
        <h3>
          {level && <Mark of={level} />}
          {title}
        </h3>
        {jobs.length > limit && (
          <Action aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? 'Show less' : `Show all ${jobs.length}`}
          </Action>
        )}
      </header>
      <ul className="list glides">
        <Glide />
        <AnimatePresence initial={false}>
          {shown.map(job => (
            <Row key={keyOf(job)} job={job} mixed={!level} picked={picks?.includes(keyOf(job))} {...actions} />
          ))}
        </AnimatePresence>
      </ul>
    </section>
  )
}

export function Shelves({ shelves }: { shelves: Shelf[] }) {
  const { picks } = useView()
  const actions = useRowActions()
  const show = (shelf: Shelf) => (
    <ShelfOfJobs
      key={shelf.title}
      shelf={shelf}
      actions={actions}
      closed={shelf.level === 'cant_apply' && shelves.length > 1 && !picks}
    />
  )
  const [first, ...rest] = shelves
  return (
    <div className="shelves" onKeyDown={moveFocus}>
      <div>{first && show(first)}</div>
      <div>{rest.map(show)}</div>
    </div>
  )
}
