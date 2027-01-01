import { useState } from 'react'
import type { Talk } from '../api'
import { call } from '../connection'
import { Question } from './fields'
import type { Find } from './options'
import { Turn, useTrouble } from './turn'

/** Goes through questions that the server asks one by one. */
export function useTalk(first: Talk, onEnd: (last: Talk) => void) {
  const [talk, setTalk] = useState(first)
  const { trouble, attempt } = useTrouble()
  const { id } = talk
  const go = async (next: () => Promise<Talk>) => {
    const now = await attempt(next)
    if (now?.field) setTalk(now)
    else if (now) onEnd(now)
  }
  const find: Find = words => call('matching', { id, words })
  return {
    ...talk,
    trouble: trouble || talk.problem,
    find,
    answer: (values: string[]) => void go(() => call('answer', { id, values })),
    back: () => void go(() => call('back', { id })),
  }
}

export function TalkTurn({ talk }: { talk: ReturnType<typeof useTalk> }) {
  const { field, first, understood, trouble, find, answer, back } = talk
  return (
    <Turn key={field!.ask}>
      {understood && (
        <p className="understood">
          <span>I understood</span>
          {understood}
        </p>
      )}
      <Question field={field!} trouble={trouble} find={find} onAnswer={answer} onBack={first ? undefined : back} />
    </Turn>
  )
}

export const TalkTurns = ({ first, onEnd }: { first: Talk; onEnd: (last: Talk) => void }) => (
  <TalkTurn talk={useTalk(first, onEnd)} />
)
