import { useReducedMotion } from 'motion/react'
import { Fragment, useEffect, useRef } from 'react'
import type { Text } from '../api'
import { call } from '../connection'
import { useData } from '../data'
import { nameOfJob } from '../jobs/lists'
import { useActions } from '../page'
import { More, type Part } from '../paper/more'
import { go, type Route } from '../route'
import { Beside } from '../ui/beside'
import { useCopy } from '../ui/copy'
import { Mark } from '../ui/marks'
import { useOnce } from '../ui/once'
import { Action, GlassAction, useNarrow } from '../ui/parts'
import { Screen } from '../ui/screen'
import { TalkTurns } from '../ui/talk'
import { Trouble } from '../ui/turn'
import { Editor, placesIn, type Place } from './editor'
import { needOf } from './needs'
import { Proofs, Remark, Tips } from './remarks'
import { useWritten } from './written'

function partsOf({ mayAsk, tips, proofs, by }: Text): Part[] {
  const parts: (Part | false)[] = [
    !!mayAsk && { id: 'ready', title: 'Be ready for this', jump: false, body: <p>{mayAsk}</p> },
    tips.length > 0 && { id: 'tips', title: 'What the guides say', jump: false, body: <Tips tips={tips} /> },
    proofs.length > 0 && {
      id: 'proofs',
      title: 'Where each sentence comes from',
      jump: false,
      body: <Proofs by={by} proofs={proofs} />,
    },
  ]
  return parts.filter(part => !!part)
}

const State = ({ text: { toFix, state, next } }: { text: Text }) => (
  <div className="verdict" role="status">
    <Mark key={String(toFix > 0)} of={toFix > 0 ? 'ask_first' : 'can_apply'} big />
    <div>
      <h3>{state}</h3>
      {next && <p>{next}</p>}
    </div>
  </div>
)

const About = ({ text: { by, file }, trouble }: { text: Text; trouble: string }) => (
  <div className="about">
    {trouble ? <Trouble text={trouble} /> : <p>Change the text as you like. Each change is saved and checked.</p>}
    {by && <p>First draft by {by}.</p>}
    {file && <p className="path">As a file: {file}</p>}
  </div>
)

interface PageProps {
  route: Route
  first: Text
}

function Page({ route: { tab, job: id, text: number }, first }: PageProps) {
  const at = { job: id!, text: number! }
  const narrow = useNarrow()
  const still = useReducedMotion()
  const { say, openSheet, closeSheet, attempt } = useActions()
  const copy = useCopy()
  const { value: job } = useData('job', { id: at.job })
  const written = useWritten(at, first)
  const field = useRef<HTMLTextAreaElement>(null)
  const { name, kind, question, subject, body, found, toFix, trouble, change, save } = written

  const leave = () => go({ tab, job: id })
  const make = async (what: Route['make']) => {
    if (await save()) go({ tab, job: id, text: number, make: what })
  }
  const remove = async (button: Element) => {
    await save()
    const talk = await attempt(call('askToRemove', at))
    if (!talk) return
    const end = (said?: string) => {
      closeSheet()
      if (!said) return
      leave()
      say({ text: said })
    }
    openSheet(name, <TalkTurns first={talk} onEnd={({ said }) => end(said)} />, button)
  }

  const places = placesIn(body, found)
  const show = ({ start, end, nth }: Place) => {
    field.current!.focus({ preventScroll: true })
    field.current!.setSelectionRange(start, end)
    document
      .querySelector(`.editor [data-starts~="${nth}"]`)
      ?.scrollIntoView({ behavior: still ? 'auto' : 'smooth', block: 'center' })
  }
  const remarkAt = (nth: number, place?: Place) => (
    <Remark
      remark={found[nth]!}
      onShow={place && (() => show(place))}
      onTrue={() => void written.confirm(found[nth]!.words!)}
    />
  )
  const keyAt = (nth: number) => `${found[nth]!.words}${found[nth]!.why}`
  const beside = places.map(place => ({
    key: keyAt(place.nth),
    place: place.nth,
    body: remarkAt(place.nth, place),
  }))
  const nowhere = [...found.keys()].filter(nth => !places.some(place => place.nth === nth))
  const state = <State text={written} />
  const head = (
    <>
      {!narrow && state}
      <About text={written} trouble={trouble} />
      {nowhere.map(nth => (
        <Fragment key={keyAt(nth)}>{remarkAt(nth)}</Fragment>
      ))}
    </>
  )

  const files = kind === 'letter'
  const makeFiles = () => void make('files')
  const copied = toFix > 0 ? 'Copied, but there is still something to fix in it.' : 'Copied the text.'
  return (
    <Screen
      title={name}
      className="text"
      onClose={leave}
      returnTo={() => needOf(at.text)}
      bar={
        <>
          <GlassAction icon="back" label="Back to the job" onClick={leave} />
          <span className="space" />
          {files && !narrow && <GlassAction onClick={makeFiles}>Word and PDF</GlassAction>}
          <GlassAction primary onClick={() => void copy(body, copied)}>
            Copy the text
          </GlassAction>
        </>
      }
    >
      <div className="sides">
        <article className="page">
          <header>
            <h2>{name}</h2>
            {job && <p>{nameOfJob(job)}</p>}
          </header>
          {narrow && state}
          {question && <h4>{question}</h4>}
          {subject !== undefined && (
            <div className="subject">
              <input aria-label="Subject" value={subject} onChange={event => change({ subject: event.target.value })} />
              <Action onClick={() => void copy(subject, 'Copied the subject.')}>Copy the subject</Action>
            </div>
          )}
          <Editor label={name} text={body} places={places} field={field} onChange={body => change({ body })} />
          <div className="ends">
            {files && narrow && <Action onClick={makeFiles}>Word and PDF</Action>}
            <Action onClick={() => void make(kind)}>Start again</Action>
            <Action aria-haspopup="dialog" onClick={event => void remove(event.currentTarget)}>
              Remove
            </Action>
          </div>
        </article>
        {narrow ? (
          <section className="beneath" aria-label="Checks">
            {head}
            <ul>
              {beside.map(({ key, body }) => (
                <li key={key}>{body}</li>
              ))}
            </ul>
          </section>
        ) : (
          <Beside label="Checks" head={head} notes={beside} text={body} />
        )}
      </div>
      <More parts={partsOf(written)} />
    </Screen>
  )
}

/** A text for an application. The user changes, copies and sends it; jobproof only checks it. */
export function TextPage({ route }: { route: Route }) {
  const { tab, job, text } = route
  const { say } = useActions()
  const { value, problem } = useOnce(() => call('text', { job: job!, text: text! }))
  useEffect(() => {
    if (!problem) return
    go({ tab, job })
    say({ text: problem.message })
  }, [problem])
  return value ? <Page route={route} first={value} /> : null
}
