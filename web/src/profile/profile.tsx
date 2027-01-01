import type { Opening } from '../api'
import { useData } from '../data'
import { JobSites } from '../places/sites'
import { go } from '../route'
import { Icon } from '../ui/icon'
import { Action, Glide } from '../ui/parts'
import { useChange } from './change'
import { LookSettings } from './look'

const waiting: Record<Exclude<Opening, ''>, { text: string; button: string }> = {
  questions: { text: 'I still have questions for you.', button: 'Answer them' },
  findings: { text: 'What I found in your files isn’t saved yet.', button: 'Look at it' },
  again: { text: 'I can find more in your resume files now.', button: 'Read them again' },
}

/** What the user left for later. */
function Waiting() {
  const { value: start } = useData('start', {})
  if (!start?.opens) return null
  const { opens } = start
  const { text, button } = waiting[opens]
  return (
    <section className="group fact aside" aria-label="Open">
      <b>{text}</b>
      <Action primary onClick={() => go({ tab: 'profile', setup: opens })}>
        {button}
      </Action>
    </section>
  )
}

function Told() {
  const { value: profile, problem } = useData('told', {})
  const change = useChange()
  if (problem) return <p role="alert">{problem.message}</p>
  return (
    <section className="group" aria-label="What you told me">
      <ul className="list glides">
        <Glide />
        {profile?.told.map(({ id, name, answer }) => (
          <li key={id}>
            <button
              type="button"
              className="face"
              aria-haspopup="dialog"
              onClick={({ currentTarget: button }) => void change({ id, title: name, button })}
            >
              <span className="words told">
                <b>{name}</b>
                <span>{answer}</span>
              </span>
              <Icon name="next" />
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}

export function Profile() {
  const { value: profile } = useData('told', {})
  const { value: start } = useData('start', {})
  return (
    <div className="columns">
      <div className="stack">
        <Waiting />
        <Told />
      </div>
      <div className="stack">
        <JobSites />
        <LookSettings />
        {profile && (
          <p className="soft path">
            jobproof {start?.version}. Your files are in {profile.folder}
          </p>
        )}
      </div>
    </div>
  )
}
