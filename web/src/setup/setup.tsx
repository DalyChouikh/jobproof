import { motion } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import type { Talk } from '../api'
import { call } from '../connection'
import { refresh } from '../data'
import { useFind } from '../jobs/search'
import { useActions, useView } from '../page'
import { go, routeNow, type Route } from '../route'
import { useFocusBack } from '../ui/focus'
import { useKeys } from '../ui/keys'
import { Mark } from '../ui/marks'
import { Action, GlassAction } from '../ui/parts'
import { TalkTurn, useTalk } from '../ui/talk'
import { Turn } from '../ui/turn'
import { Findings } from './findings'

const answersStay = 'Your answers are saved. I ask the rest when you come back.'

function Progress({ at, of }: { at: number; of: number }) {
  return (
    <div className="way">
      <div role="progressbar" aria-label="Questions" aria-valuenow={at} aria-valuemin={1} aria-valuemax={of}>
        <motion.i initial={false} animate={{ scaleX: at / of }} />
      </div>
      <span>
        {at} of {of}
      </span>
    </div>
  )
}

interface QuestionsProps {
  first: Talk
  greets: boolean
  onEnd: (last: Talk) => void
}

function Questions({ first, greets, onEnd }: QuestionsProps) {
  const talk = useTalk(first, onEnd)
  const { greeting, at, of } = talk
  return (
    <>
      {at && of && <Progress at={at} of={of} />}
      {greets && greeting && <p className="greeting">{greeting}</p>}
      <TalkTurn talk={talk} />
    </>
  )
}

interface AskProps extends Omit<QuestionsProps, 'first'> {
  method: 'interview' | 'readAgain'
}

/** Gets a new row of questions each time, because an old one may be over. */
function Ask({ method, greets, onEnd }: AskProps) {
  const { attempt } = useActions()
  const [first, setFirst] = useState<Talk>()
  useEffect(() => {
    let here = true
    void attempt(call(method, {})).then(talk => here && setFirst(talk))
    return () => void (here = false)
  }, [method, attempt])
  const over = first && !first.field
  useEffect(() => {
    if (over) onEnd(first)
  }, [over])
  return first?.field ? <Questions first={first} greets={greets} onEnd={onEnd} /> : null
}

function Ready({ about, onFind, onClose }: { about?: string; onFind: () => void; onClose: () => void }) {
  return (
    <Turn>
      <Mark of="can_apply" big />
      <h2>I know what to look for now</h2>
      <p>
        {about} You can change every answer in your profile. Next, I can look on the job sites for ads that fit you.
      </p>
      <div className="ends">
        <Action onClick={onClose}>Not now</Action>
        <Action primary icon="find" onClick={onFind}>
          Find jobs
        </Action>
      </div>
    </Turn>
  )
}

/** Everything that jobproof asks before it can check a job, and what it found in the user's files. */
export function Setup({ route: { tab, setup: part } }: { route: Route }) {
  const { sheet } = useView()
  const { attempt, say } = useActions()
  const { find } = useFind()
  const [moved, setMoved] = useState(false)
  const [ready, setReady] = useState<Talk>()
  const [later, setLater] = useState(answersStay)
  const view = useRef<HTMLElement>(null)
  const scroller = useRef<HTMLDivElement>(null)

  const close = (text?: string) => {
    go({ tab: routeNow().tab })
    refresh()
    if (text) say({ text })
  }
  const show = (setup: Route['setup']) => {
    setMoved(true)
    go({ tab, setup })
  }
  const goOn = async (said?: string) => {
    const start = await attempt(call('start', {}))
    if (start?.opens) show(start.opens)
    else if (start) close(said)
  }
  const postpone = () => close(ready || part === 'again' ? undefined : later)

  useKeys(({ key }) => {
    if (key === 'Escape' && !sheet) postpone()
  })
  useEffect(() => {
    setLater(answersStay)
    scroller.current?.scrollTo(0, 0)
  }, [part])
  useEffect(() => {
    document.title = 'Your profile – jobproof'
    scroller.current?.focus({ preventScroll: true })
    return () => void (document.title = 'jobproof')
  }, [])
  useFocusBack(view, () => document.querySelector<HTMLElement>('.tabs [aria-current]'))
  return (
    <motion.main
      ref={view}
      className="paper setup"
      aria-label="Your profile"
      initial={{ opacity: 0, y: 32 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, y: 32, pointerEvents: 'none', transition: { duration: 0.15 } }}
    >
      <div className="scroll" ref={scroller} tabIndex={-1}>
        <div className="fade" />
        <div className="page">
          {ready ? (
            <Ready
              about={ready.said}
              onClose={() => close()}
              onFind={() => {
                go({ tab: 'search' })
                refresh()
                void find()
              }}
            />
          ) : part === 'findings' ? (
            <Findings onLater={setLater} onEnd={said => void goOn(said)} />
          ) : part === 'again' ? (
            <Ask key="again" greets method="readAgain" onEnd={({ said }) => void goOn(said)} />
          ) : (
            <Ask
              key="questions"
              method="interview"
              greets={!moved}
              onEnd={last => (last.found ? show('findings') : setReady(last))}
            />
          )}
        </div>
      </div>
      <div className="bar">
        <GlassAction icon="back" onClick={postpone}>
          {ready ? 'Close' : 'Later'}
        </GlassAction>
      </div>
    </motion.main>
  )
}
