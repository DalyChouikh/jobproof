import { Fragment, type ReactNode } from 'react'
import type { Dated, Job } from '../api'
import { useAskNote } from '../jobs/note'
import { Needs } from '../prepare/needs'
import { useCopy } from '../ui/copy'
import { OutLink } from '../ui/link'
import { Action } from '../ui/parts'
import type { Tab } from '../ui/tabs'
import { Ad } from './ad'
import type { Proofs } from './proofs'

const Days = ({ days, across }: { days: Dated[]; across?: boolean }) => (
  <ul className={across ? 'facts across' : 'facts'}>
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

export const Score = ({ job }: { job: Job }) => (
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
    {job.scoreNotes.length > 0 && (
      <ul className="facts">
        {job.scoreNotes.map(line => {
          const [about, skills] = line.split(/: (.*)/)
          return (
            <li key={line}>
              {skills ? <b>{about}</b> : about}
              {skills && <span>{skills}</span>}
            </li>
          )
        })}
      </ul>
    )}
  </>
)

function Questions({ questions }: { questions: string[] }) {
  const copy = useCopy()
  return (
    <>
      <ol className="questions">
        {questions.map(text => (
          <li key={text}>{text}</li>
        ))}
      </ol>
      <Action onClick={() => void copy(questions.join('\n'), 'Copied the questions.')}>Copy the questions</Action>
    </>
  )
}

function Details({ job, proofs }: { job: Job; proofs: Proofs }) {
  const parts: [title: string, body: ReactNode, shown: boolean][] = [
    ['Good to know', <GoodToKnow job={job} proofs={proofs} />, !!job.pay || job.goodToKnow.length > 0],
    [
      'Not proved by the ad',
      <ul className="facts">
        {job.unproven.map(({ what, why }) => (
          <li key={what}>
            <b>{what}</b>
            <span>{why}</span>
          </li>
        ))}
      </ul>,
      job.unproven.length > 0,
    ],
    ['Dates', <Days days={job.days} across />, job.days.length > 0],
    [
      'Links',
      <ul className="facts">
        {job.links.map(link => (
          <li key={link}>
            <OutLink to={link} />
          </li>
        ))}
      </ul>,
      job.links.length > 0,
    ],
    ['Notes and history', <History job={job} />, !!job.id],
  ]
  return (
    <div className="details">
      {parts.map(
        ([title, body, shown]) =>
          shown && (
            <Fragment key={title}>
              <h4>{title}</h4>
              <div>{body}</div>
            </Fragment>
          ),
      )}
    </div>
  )
}

export type SectionName = 'result' | 'ad' | 'apply' | 'ask' | 'score' | 'details'

interface Section extends Tab<SectionName> {
  body: ReactNode
}

/** What the user can turn to. A narrow window has no room for the result beside the rest. */
export function sectionsOf(job: Job, proofs: Proofs, result?: ReactNode): Section[] {
  const sections: (Section | false)[] = [
    !!result && {
      value: 'result',
      label: 'Answer',
      body: (
        <>
          {result}
          <Score job={job} />
        </>
      ),
    },
    { value: 'ad', label: 'The ad', body: <Ad job={job} {...proofs} /> },
    { value: 'apply', label: 'Apply', body: <Needs job={job} /> },
    job.questions.length > 0 && {
      value: 'ask',
      label: 'Ask them',
      count: job.questions.length,
      body: <Questions questions={job.questions} />,
    },
    !result && job.scoreParts.length > 0 && { value: 'score', label: 'Score', body: <Score job={job} /> },
    { value: 'details', label: 'Details', body: <Details job={job} proofs={proofs} /> },
  ]
  return sections.filter(section => !!section)
}
