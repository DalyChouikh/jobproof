import { useEffect, useEffectEvent, useState } from 'react'
import type { Talk } from '../api'
import { call, windowId } from '../connection'
import { useData, useWork } from '../data'
import { useChange } from '../profile/change'
import { Icon } from '../ui/icon'
import { Mark } from '../ui/marks'
import { Action, Glide } from '../ui/parts'
import { TalkTurns } from '../ui/talk'
import { Busy, Trouble, Turn, useTrouble } from '../ui/turn'

const buttons: Record<string, string> = { save: 'Save', read: 'Let an AI read it too', keep: 'Keep what I have' }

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
  if (consent?.field) return <TalkTurns first={consent} onEnd={() => setConsent(undefined)} />

  const settle = async (choice: string) => {
    if (choice === 'read') return setConsent(await attempt(() => call('askToRead', { window: windowId })))
    const said = await attempt(() => call('settle', { choice }))
    if (said) onEnd(said.text)
  }
  const news = reading?.id === before ? undefined : reading
  const open = findings.lines.some(({ missing }) => missing)
  const choices = findings.choice!.options!.toReversed()
  return (
    <Turn
      ends={
        news?.state !== 'running' &&
        choices.map(({ value }, index) => (
          <Action key={value} primary={index === choices.length - 1} onClick={() => void settle(value)}>
            {value === 'save' && open ? 'Save the rest' : buttons[value]}
          </Action>
        ))
      }
    >
      <header>
        <h2>Here is what I found</h2>
        <p>Nothing is saved yet. {open ? 'What is missing, I ask you next.' : 'Open a line to correct it.'}</p>
      </header>
      <ul className="list glides">
        <Glide />
        {findings.lines.map(({ id, name, text, missing }) => (
          <li key={id}>
            <button
              type="button"
              className="face"
              aria-haspopup="dialog"
              onClick={() => void change({ id, title: name })}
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
      {news?.state === 'running' && (
        <Busy
          title={`${news.by} ${news.waits ? 'reads your resume next' : 'is reading your resume'}`}
          about="This can take a minute."
          onStop={() => void attempt(() => call('stop', { id: news.id }))}
        />
      )}
      <Trouble text={trouble || news?.problem} />
    </Turn>
  )
}
