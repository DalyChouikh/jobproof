import { useEffect, useEffectEvent, useState } from 'react'
import type { Talk } from '../api'
import { call, windowId } from '../connection'
import { useData, useWork } from '../data'
import { useChange } from '../profile/change'
import { Question } from '../ui/fields'
import { Icon } from '../ui/icon'
import { Mark } from '../ui/marks'
import { Glide } from '../ui/parts'
import { TalkTurns } from '../ui/talk'
import { Busy, Trouble, useTrouble } from '../ui/turn'

interface FindingsProps {
  /** What happens to the findings when the user leaves now. */
  onLater: (text: string) => void
  onEnd: (said?: string) => void
}

/** What the user's files say, for a yes before it's saved. */
export function Findings({ onLater, onEnd }: FindingsProps) {
  const { value: findings, problem } = useData('findings', {})
  const { value: unread } = useData('unread', {})
  const reading = useWork(({ kind }) => kind === 'resumes')
  const [before] = useState(reading?.state === 'running' ? undefined : reading?.id)
  const [consent, setConsent] = useState<Talk>()
  const { trouble, attempt } = useTrouble()
  const change = useChange()

  const later = findings?.later
  const nothing = findings && !findings.lines.length
  const tellLater = useEffectEvent(onLater)
  const end = useEffectEvent(onEnd)
  useEffect(() => {
    if (nothing) end()
    else if (later) tellLater(later)
  }, [later, nothing])

  if (!findings) return problem ? <Trouble text={problem.message} /> : null
  const settle = async (choice: string) => {
    if (choice === 'read') return setConsent(await attempt(() => call('askToRead', { window: windowId })))
    const said = await attempt(() => call('settle', { choice }))
    if (said) onEnd(said.text)
  }
  const news = reading?.id === before ? undefined : reading
  return (
    <div className="findings">
      <header>
        <h2>Here is what I found</h2>
        <p>All of it comes from your files. Nothing is saved yet, and you can change each line.</p>
      </header>
      <ul className="list glides">
        <Glide />
        {findings.lines.map(({ id, name, text, missing }) => (
          <li key={id}>
            <button
              type="button"
              className="face"
              aria-haspopup="dialog"
              onClick={({ currentTarget: button }) => void change({ id, title: name, button })}
            >
              <Mark of={missing ? 'ask_first' : 'can_apply'} />
              <span className="words told">
                <b>{name}</b>
                <span>{text}</span>
              </span>
              <Icon name="next" />
            </button>
          </li>
        ))}
      </ul>
      {news?.said && <p className="soft">{news.said}</p>}
      {!news?.said && unread?.map(text => <Trouble key={text} text={text} />)}
      {news?.state === 'running' ? (
        <Busy
          title={`${news.by} ${news.waits ? 'reads your resume next' : 'is reading your resume'}`}
          about="This can take a minute. I check every answer against the file."
          onStop={() => void attempt(() => call('stop', { id: news.id }))}
        />
      ) : consent?.field ? (
        <TalkTurns first={consent} onEnd={() => setConsent(undefined)} />
      ) : (
        <Question
          field={findings.choice!}
          trouble={trouble || news?.problem}
          onAnswer={([choice]) => void settle(choice!)}
        />
      )}
    </div>
  )
}
