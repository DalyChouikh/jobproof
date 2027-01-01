import { useEffect, useState, type ReactNode } from 'react'
import type { Field, Talk } from '../api'
import { call } from '../connection'
import { useWork } from '../data'
import { useActions } from '../page'
import { Question } from './fields'
import type { Find } from './options'
import { Busy, Trouble, Turn, useTrouble } from './turn'

/** What the user typed and didn't send, so that it's still there when they come back. */
export type Unsent = Map<string, string[]>

const questionOf = ({ ask, picked }: Field) => ask + JSON.stringify(picked)

/** Goes through questions that the server asks one by one, and waits for its work in between. */
export function useTalk(first: Talk, onEnd: (last: Talk) => void, unsent?: Unsent) {
  const [talk, setTalk] = useState(first)
  const { trouble, attempt } = useTrouble()
  const actions = useActions()
  const { id, work, field } = talk
  const running = useWork(one => one.id === work)

  const go = async (next: () => Promise<Talk>) => {
    const now = await attempt(next)
    if (now?.field || now?.work) setTalk(now)
    else if (now) onEnd(now)
  }
  const answer = async (values: string[]) => {
    const now = await call('answer', { id, values })
    if (!now.problem) unsent?.delete(questionOf(field!))
    return now
  }
  const worked = !!running && running.state !== 'running'
  useEffect(() => {
    if (worked) void go(() => call('talk', { id }))
  }, [worked, work])

  const find: Find = words => call('matching', { id, words })
  return {
    ...talk,
    running,
    trouble: trouble || talk.problem,
    find,
    typed: field && unsent?.get(questionOf(field)),
    onType: (values: string[]) => void unsent?.set(questionOf(field!), values),
    answer: (values: string[]) => void go(() => answer(values)),
    back: () => void go(() => call('back', { id })),
    stop: () => void actions.attempt(call('stop', { id: work! })),
  }
}

interface TalkTurnProps {
  talk: ReturnType<typeof useTalk>
  /** Stands above the question. */
  children?: ReactNode
}

export function TalkTurn({ talk, children }: TalkTurnProps) {
  const { work, running, field, first, stages, trouble, find, typed, onType, answer, back, stop } = talk
  if (work) {
    return (
      <Turn key="work">
        {children}
        {running && (
          <Busy
            title={running.says!}
            about={running.waits ? 'It starts when the AI is done with something else.' : running.hint}
            slowly="You can leave this page. I tell you when it’s ready."
            onStop={stop}
          />
        )}
        <Trouble text={trouble} />
      </Turn>
    )
  }
  return (
    <Question
      key={field!.ask}
      field={typed ? { ...field!, picked: typed } : field!}
      keeps={!!stages}
      trouble={trouble}
      find={find}
      onType={onType}
      onAnswer={answer}
      onBack={first ? undefined : back}
    >
      {children}
    </Question>
  )
}

export const TalkTurns = ({ first, onEnd }: { first: Talk; onEnd: (last: Talk) => void }) => (
  <TalkTurn talk={useTalk(first, onEnd)} />
)
