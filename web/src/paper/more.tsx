import type { ReactNode } from 'react'
import type { Dated, Job } from '../api'
import { useAskNote } from '../jobs/note'
import { OutLink } from '../ui/link'
import { Action } from '../ui/parts'
import type { Proofs } from './proofs'

export interface Part {
  id: string
  title: string
  jump: boolean
  body: ReactNode
}

const Days = ({ days }: { days: Dated[] }) => (
  <ul className="facts">
    {days.map(({ what, detail, day }, index) => (
      <li key={index}>
        <b>{what}</b>
        <span>{[day, detail].filter(Boolean).join('. ')}</span>
      </li>
    ))}
  </ul>
)

function GoodToKnow({ job, proofs: { quotes, show } }: { job: Job; proofs: Proofs }) {
  const pay = job.pay ? [{ about: job.pay.check, says: job.pay.why, quote: job.pay.quote ?? '' }] : []
  return (
    <ul className="facts">
      {[...pay, ...job.goodToKnow].map(({ about, says, quote }) => (
        <li key={about + quote}>
          <b>{about}</b>
          <span>{says}</span>
          {quotes.includes(quote) && (
            <button type="button" className="cite" onClick={() => show(quote)}>
              <mark>{quote}</mark>
            </button>
          )}
        </li>
      ))}
    </ul>
  )
}

function History({ job }: { job: Job }) {
  const askNote = useAskNote()
  return (
    <>
      {job.notes?.split('\n').map((line, index) => (
        <p key={index}>{line}</p>
      ))}
      <Days days={job.history} />
      <Action onClick={event => askNote([job.id!], job.title, event.currentTarget)}>Add a note</Action>
    </>
  )
}

const Score = ({ job }: { job: Job }) => (
  <>
    <ul className="parts">
      {job.scoreParts.map(({ name, got, of, unknown, why }) => (
        <li key={name}>
          <b>{name}</b>
          <b>{unknown ? 'not known' : `${got} of ${of}`}</b>
          {!unknown && of > 0 && <meter aria-label={name} value={got} max={of} />}
          {why && <span>{why}</span>}
        </li>
      ))}
    </ul>
    {job.scoreNotes.map(line => (
      <p key={line}>{line}</p>
    ))}
  </>
)

export function partsOf(job: Job, proofs: Proofs): Part[] {
  const parts: (Part | false | undefined)[] = [
    job.warnings.length > 0 && {
      id: 'warnings',
      title: 'Watch out',
      jump: true,
      body: job.warnings.map(text => <p key={text}>{text}</p>),
    },
    job.questions.length > 0 && {
      id: 'questions',
      title: 'Ask them',
      jump: true,
      body: (
        <>
          <p>The ad doesn’t say everything. You could ask:</p>
          <ul className="facts">
            {job.questions.map(text => (
              <li key={text}>{text}</li>
            ))}
          </ul>
        </>
      ),
    },
    job.resumeToSend && {
      id: 'resume',
      title: 'Resume to send',
      jump: true,
      body: (
        <ul className="facts">
          <li>
            <b>{job.resumeToSend.name}</b>
            {job.resumeToSend.why && <span>{job.resumeToSend.why}</span>}
            {job.resumeToSend.path && <span>{job.resumeToSend.path}</span>}
          </li>
        </ul>
      ),
    },
    (job.goodToKnow.length > 0 || job.pay) && {
      id: 'extras',
      title: 'Good to know',
      jump: true,
      body: <GoodToKnow job={job} proofs={proofs} />,
    },
    job.scoreParts.length > 0 && {
      id: 'score',
      title: `Score ${job.score} of 100`,
      jump: false,
      body: <Score job={job} />,
    },
    job.unproven.length > 0 && {
      id: 'dropped',
      title: 'What doesn’t count',
      jump: false,
      body: (
        <>
          <p>The AI also said this, but the ad doesn’t prove it.</p>
          <ul className="facts">
            {job.unproven.map(({ what, why }) => (
              <li key={what}>
                <b>{what}</b>
                <span>{why}</span>
              </li>
            ))}
          </ul>
        </>
      ),
    },
    {
      id: 'links',
      title: 'Dates and links',
      jump: false,
      body: (
        <>
          <Days days={job.days} />
          <ul className="facts">
            {job.links.map(link => (
              <li key={link}>
                <OutLink to={link} />
              </li>
            ))}
          </ul>
        </>
      ),
    },
    !!job.id && { id: 'history', title: 'Notes and history', jump: false, body: <History job={job} /> },
  ]
  return parts.filter(part => !!part)
}

export const More = ({ parts }: { parts: Part[] }) => (
  <div className="more">
    {parts.map(({ id, title, body }) => (
      <section key={id} data-part={id}>
        <h3>{title}</h3>
        {body}
      </section>
    ))}
  </div>
)
