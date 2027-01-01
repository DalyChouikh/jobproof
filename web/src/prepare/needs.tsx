import { useState } from 'react'
import type { Job, Need } from '../api'
import { call } from '../connection'
import { useData } from '../data'
import { useActions } from '../page'
import { go, useRoute } from '../route'
import { Icon } from '../ui/icon'
import { Action, Glide } from '../ui/parts'

const shortList = 4

/** The row of one thing that a job needs, or else the job itself. */
export const needOf = (place: string | number) =>
  document.querySelector<HTMLElement>(`[data-need="${place}"]`) ?? document.querySelector<HTMLElement>('.paper .scroll')

const isFirst = ({ make, ready, now }: Need) => make === 'resume' || ready || now

function NeedRow({ need: { make, text, name, note, why, ready, now }, onOpen }: { need: Need; onOpen: () => void }) {
  const isText = make !== 'resume'
  return (
    <li>
      <button type="button" className="face" data-need={text ?? make} onClick={onOpen}>
        <span className="words whole">
          <b>{name}</b>
          {note && !(now && isText) && <span>{note}</span>}
          {why && <span>{why}</span>}
        </span>
        <Icon name={ready || !isText ? 'next' : 'plus'} />
      </button>
    </li>
  )
}

function NeedsOfJob({ id }: { id: number }) {
  const { tab } = useRoute()
  const [all, setAll] = useState(false)
  const { value: needs, problem } = useData('needs', { id })
  if (!needs) return problem ? <p>{problem.message}</p> : null
  const first = needs.filter(isFirst)
  const others = needs.filter(need => !isFirst(need))
  const room = all ? others.length : Math.max(0, shortList - first.length)
  return (
    <>
      <ul className="list glides">
        <Glide />
        {[...first, ...others.slice(0, room)].map(need => (
          <NeedRow
            key={need.text ?? need.make}
            need={need}
            onOpen={() => go({ tab, job: id, ...(need.text ? { text: need.text } : { make: need.make }) })}
          />
        ))}
      </ul>
      {others.length > shortList - first.length && (
        <Action aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? 'Show less' : 'More texts'}
        </Action>
      )}
    </>
  )
}

function SaveFirst({ job: { link, resumeToSend } }: { job: Job }) {
  const { tab } = useRoute()
  const { attempt } = useActions()
  const save = async () => {
    const saved = await attempt(call('prepareLead', { link: link! }))
    if (saved) go({ tab, job: saved.id })
  }
  return (
    <>
      {resumeToSend && (
        <ul className="facts">
          <li>
            <b>Send {resumeToSend.name}</b>
            {resumeToSend.why && <span>{resumeToSend.why}</span>}
          </li>
        </ul>
      )}
      <p>I can help with a resume for this job, a cover letter, questions in the form, and emails.</p>
      <Action onClick={save}>Save and prepare</Action>
    </>
  )
}

/** What the application can need: a resume, texts, and what is written already. */
export const Needs = ({ job }: { job: Job }) => (job.id ? <NeedsOfJob id={job.id} /> : <SaveFirst job={job} />)
