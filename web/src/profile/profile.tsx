import { motion } from 'motion/react'
import { useId, type ReactNode } from 'react'
import { AIChoice, whatItGets } from '../ai/choice'
import type { Opening, Told } from '../api'
import { useData } from '../data'
import { JobSites } from '../places/sites'
import { go, routeNow, useRoute } from '../route'
import { Icon, type IconName } from '../ui/icon'
import { Action, Glide, quick, useNarrow } from '../ui/parts'
import { useChange } from './change'
import { ThisApp } from './look'

interface Part {
  id: string
  name: string
  icon: IconName
  body: ReactNode
}

const icons: Record<string, IconName> = { job: 'job', you: 'person', papers: 'file', ai: 'chip' }

function Rows({ rows }: { rows: Told[] }) {
  const change = useChange()
  return (
    <section className="group">
      <ul className="list glides">
        <Glide />
        {rows.map(({ id, name, brief }) => (
          <li key={id}>
            <button
              type="button"
              className="face setting"
              aria-haspopup="dialog"
              onClick={() => void change({ id, title: name })}
            >
              <b>{name}</b>
              <span data-open={!brief || undefined}>{brief || 'Add'}</span>
              <Icon name="next" />
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}

/** The parts of the profile, the first one open when there is room for two columns. */
export function useParts(): { parts: Part[]; open?: Part } {
  const { part } = useRoute()
  const narrow = useNarrow()
  const { value: profile } = useData('told', {})
  if (!profile) return { parts: [] }
  const parts: Part[] = [
    ...profile.sections.map(({ id, name, rows }) => ({
      id,
      name,
      icon: icons[id]!,
      body:
        id === 'ai' ? (
          <AIChoice>
            <p className="soft">{whatItGets}</p>
          </AIChoice>
        ) : (
          <Rows rows={rows} />
        ),
    })),
    { id: 'sites', name: 'Job sites', icon: 'globe', body: <JobSites /> },
    { id: 'app', name: 'This app', icon: 'sliders', body: <ThisApp /> },
  ]
  return { parts, open: parts.find(({ id }) => id === part) ?? (narrow ? undefined : parts[0]) }
}

const waiting: Record<Exclude<Opening, ''>, { text: string; button: string }> = {
  questions: { text: 'Your setup isn’t finished.', button: 'Go on' },
  findings: { text: 'What I found in your files isn’t saved yet.', button: 'Look at it' },
  again: { text: 'I can find more in your resume files now.', button: 'Read them again' },
}

const open = (to: Partial<ReturnType<typeof routeNow>>) => go({ ...routeNow(), ...to })

/** What the user left for later. */
function Waiting() {
  const { value: start } = useData('start', {})
  if (!start?.opens) return null
  const { opens, setupBegun } = start
  const { text, button } = waiting[opens]
  return (
    <section className="group aside" aria-label="Open">
      <b>{text}</b>
      <Action primary onClick={() => open({ setup: setupBegun ? opens : 'welcome' })}>
        {button}
      </Action>
    </section>
  )
}

function PartList({ parts, current }: { parts: Part[]; current?: string }) {
  const id = useId()
  const { value: start } = useData('start', {})
  return (
    <nav className="sections" aria-label="Profile">
      <ul className="list glides">
        <Glide />
        {parts.map(part => (
          <li key={part.id}>
            <button
              type="button"
              className="face"
              aria-current={part.id === current ? 'page' : undefined}
              onClick={() => open({ part: part.id })}
            >
              {part.id === current && <motion.i layoutId={id} transition={quick} />}
              <Icon name={part.icon} size={24} />
              <span>{part.name}</span>
              {!current && <Icon name="next" />}
            </button>
          </li>
        ))}
      </ul>
      {start?.setupDone && (
        <Action flat onClick={() => open({ setup: 'welcome' })}>
          Go through the setup again
        </Action>
      )}
    </nav>
  )
}

export function Profile() {
  const narrow = useNarrow()
  const { problem } = useData('told', {})
  const { parts, open: shown } = useParts()
  if (problem) return <p role="alert">{problem.message}</p>
  return (
    <>
      <Waiting />
      <div className="profile">
        {(!narrow || !shown) && <PartList parts={parts} current={narrow ? undefined : shown?.id} />}
        {shown && (
          <section key={shown.id} className="part" aria-label={shown.name}>
            {!narrow && <h2>{shown.name}</h2>}
            {shown.body}
          </section>
        )}
      </div>
    </>
  )
}
