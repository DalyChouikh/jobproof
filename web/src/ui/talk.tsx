import { useState } from 'react'
import type { Talk } from '../api'
import { call } from '../connection'
import { Question, Turn, useTrouble } from './fields'

/** Goes through questions that the server asks one by one. */
export function TalkTurns({ first, onEnd }: { first: Talk; onEnd: (said: string) => void }) {
  const [talk, setTalk] = useState(first)
  const { trouble, attempt } = useTrouble()
  const go = async (next: () => Promise<Talk>) => {
    const answer = await attempt(next)
    if (answer?.field) setTalk(answer)
    else if (answer) onEnd(answer.said ?? '')
  }
  const { id, field } = talk
  return (
    <Turn key={field!.ask}>
      <Question
        field={field!}
        trouble={trouble}
        onAnswer={values => void go(() => call('answer', { id, values }))}
        onBack={talk.first ? undefined : () => void go(() => call('back', { id }))}
      />
    </Turn>
  )
}
