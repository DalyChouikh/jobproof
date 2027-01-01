import { useEffect, useState } from 'react'
import type { Talk } from '../api'
import { AIChoice, whatItGets } from '../ai/choice'
import { call } from '../connection'
import { refresh, useData } from '../data'
import { useFind } from '../jobs/search'
import { useActions } from '../page'
import { go, routeNow, type Route, type SetupPart } from '../route'
import { Mark } from '../ui/marks'
import { useOnce } from '../ui/once'
import { Action, GlassAction } from '../ui/parts'
import { Screen } from '../ui/screen'
import { TalkTurn, useTalk } from '../ui/talk'
import { Trouble, Turn } from '../ui/turn'
import { Findings } from './findings'
import { Stages } from './stages'
import { Welcome } from './welcome'

const laters: Partial<Record<SetupPart, string>> = {
  welcome: 'You can start from your profile.',
  questions: 'Your answers are saved.',
}

interface QuestionsProps {
  first: Talk
  onEnd: (last: Talk) => void
}

function Questions({ first, onEnd }: QuestionsProps) {
  const talk = useTalk(first, onEnd)
  return (
    <>
      {talk.stages && <Stages stages={talk.stages} />}
      <TalkTurn talk={talk} />
    </>
  )
}

interface AskProps extends Omit<QuestionsProps, 'first'> {
  ask: () => Promise<Talk>
}

/** Gets a new row of questions each time, because an old one may be over. */
function Ask({ ask, onEnd }: AskProps) {
  const { value: first, problem } = useOnce(ask)
  const over = first && !first.field
  useEffect(() => {
    if (over) onEnd(first)
  }, [over])
  if (problem) return <Trouble text={problem.message} />
  return first?.field ? <Questions first={first} onEnd={onEnd} /> : null
}

const AskAI = ({ onDone }: { onDone: () => void }) => (
  <AIChoice
    ends={() => (
      <Action primary onClick={onDone}>
        Continue
      </Action>
    )}
  >
    <div className="about">
      <h3>Should an AI read ads too?</h3>
      <p>{whatItGets}</p>
    </div>
  </AIChoice>
)

const tellAll = () => call('told', {})

function Ready({ onFind, onClose }: { onFind: () => void; onClose: () => void }) {
  const wanted = useOnce(tellAll).value?.sections[0]
  return (
    <Turn
      ends={
        <>
          <Action onClick={onClose}>Not now</Action>
          <Action primary icon="find" onClick={onFind}>
            Find jobs
          </Action>
        </>
      }
    >
      <header className="done">
        <Mark of="can_apply" big />
        <div>
          <h2>I know what to look for now</h2>
          <p>You can change every answer in your profile.</p>
        </div>
      </header>
      {wanted && (
        <dl className="recap" aria-label={wanted.name}>
          {wanted.rows
            .filter(({ brief }) => brief)
            .map(({ id, name, brief }) => (
              <div key={id}>
                <dt>{name}</dt>
                <dd>{brief}</dd>
              </div>
            ))}
        </dl>
      )}
    </Turn>
  )
}

/** Everything that jobproof asks before it can check a job, and what it found in the user's files. */
export function Setup({ route: { tab, part, setup } }: { route: Route }) {
  const { attempt, say } = useActions()
  const { find } = useFind()
  const done = useData('start', {}).value?.setupDone ?? false
  const [again, setAgain] = useState(setup === 'review')
  const [last, setLast] = useState<Talk>()
  const [end, setEnd] = useState<'ai' | 'ready'>()
  const [later, setLater] = useState<string>()

  const show = (setup: SetupPart) => go({ tab, part, setup })
  const close = (text?: string) => {
    go({ tab: routeNow().tab, part })
    refresh()
    if (text) say({ text })
  }
  const begin = () => {
    setAgain(done)
    show(done ? 'review' : 'questions')
  }
  const finish = (talk: Talk) => {
    setLast(talk)
    if (talk.found) show('findings')
    else setEnd(talk.asksAI ? 'ai' : 'ready')
  }
  const goOn = async (said?: string) => {
    if (last) return show(again ? 'review' : 'questions')
    const start = await attempt(call('start', {}))
    if (start?.opens) show(start.opens)
    else if (start) close(said)
  }
  const postpone = () => close(end || again ? undefined : later)
  useEffect(() => setLater(setup && laters[setup]), [setup])

  const ask = () => call('interview', { again, after: (again && last?.asked) || '' })
  const findings = setup === 'findings'
  return (
    <Screen
      title="Setup"
      className="asking"
      step={`${setup} ${end}`}
      onClose={postpone}
      returnTo={() => document.querySelector<HTMLElement>('.tabs [aria-current]')}
      bar={
        <GlassAction icon="back" onClick={postpone}>
          {end === 'ready' || again ? 'Close' : 'Later'}
        </GlassAction>
      }
    >
      <div className="page">
        {(findings || end === 'ai') && last?.stages && <Stages stages={last.stages} />}
        {end === 'ai' ? (
          <AskAI onDone={() => setEnd('ready')} />
        ) : end ? (
          <Ready
            onClose={() => close()}
            onFind={() => {
              go({ tab: 'search' })
              refresh()
              void find()
            }}
          />
        ) : setup === 'welcome' ? (
          <Welcome again={done} onStart={begin} />
        ) : findings ? (
          <Findings onLater={setLater} onEnd={said => void goOn(said)} />
        ) : setup === 'again' ? (
          <Ask key="again" ask={() => call('readAgain', {})} onEnd={({ said }) => void goOn(said)} />
        ) : (
          <Ask key="questions" ask={ask} onEnd={finish} />
        )}
      </div>
    </Screen>
  )
}
