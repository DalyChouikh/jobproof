import { useEffect, useEffectEvent, useState } from 'react'
import type { Field, Work } from '../api'
import { call, windowId } from '../connection'
import { useData, useWork } from '../data'
import { useActions, useView } from '../page'
import { useSiteSheet } from '../places/site'
import { go, useRoute } from '../route'
import { Form, Question } from '../ui/fields'
import { useVisit } from '../ui/link'
import { Action, GlassAction } from '../ui/parts'
import { Busy, Trouble, Turn, useTrouble } from '../ui/turn'

export const checkTitle = 'Check a job'

type Step =
  | { at: 'ad'; text: string; link?: string; opened?: boolean }
  | { at: 'details'; text: string; link?: string; fields: Field[] }
  | { at: 'reading'; work: number }

const isLink = (text: string) => !/\s/.test(text)

interface AdFormProps {
  step: Extract<Step, { at: 'ad' }>
  trouble?: string
  onDone: (text: string) => void
}

function AdForm({ step: { text: before, link, opened }, trouble, onDone }: AdFormProps) {
  const [text, setText] = useState(before)
  const send = () => onDone(text.trim())
  const how = opened
    ? 'The page opens in your browser. Select everything there, copy it, and paste it here.'
    : 'Copy the whole ad from its page and paste it here.'
  return (
    <Turn onSend={send}>
      <label className="field">
        <span>{link ? how : 'Paste the link of a job, or the whole text of the ad.'}</span>
        <textarea
          rows={link ? 8 : 4}
          value={text}
          placeholder={link ? undefined : 'https://…'}
          onChange={event => setText(event.target.value)}
          onKeyDown={event => {
            if (event.key !== 'Enter' || event.shiftKey || link || !isLink(text.trim())) return
            event.preventDefault()
            send()
          }}
        />
      </label>
      <Trouble text={trouble} />
      <div className="ends">
        <Action primary type="submit" disabled={!text.trim()}>
          {link || !isLink(text.trim()) ? 'Continue' : 'Check'}
        </Action>
      </div>
    </Turn>
  )
}

function CheckSheet({ first }: { first: Step }) {
  const [step, setStep] = useState(first)
  const { trouble, attempt } = useTrouble()
  const { closeSheet } = useActions()
  const { tab } = useRoute()
  const visit = useVisit()
  const openSite = useSiteSheet()
  const work = useWork(({ id }) => step.at === 'reading' && id === step.work)

  const read = async (link: string) => {
    const started = await attempt(() => call('check', { link, window: windowId }))
    if (started) setStep({ at: 'reading', work: started.id })
  }
  const take = async (text: string, link?: string) => {
    if (!link && isLink(text)) return read(text)
    const fields = await attempt(() => call('details', { text, link }))
    if (fields) setStep({ at: 'details', text, link, fields })
  }

  if (step.at === 'details') {
    const { text, link, fields } = step
    const check = async (answers: string[][]) => {
      const job = await attempt(() => call('checkText', { text, link, answers, window: windowId }))
      if (!job) return
      closeSheet()
      go({ tab, job: job.id })
    }
    return (
      <Form
        fields={fields}
        done="Check"
        trouble={trouble}
        onDone={check}
        onBack={() => setStep({ at: 'ad', text, link })}
      />
    )
  }
  if (step.at === 'ad') {
    return <AdForm key={step.link} step={step} trouble={trouble} onDone={text => void take(text, step.link)} />
  }
  if (!work || work.state === 'running' || work.state === 'done') {
    return (
      <Turn key="busy">
        <Busy
          title="Reading the job"
          about={work?.link}
          slowly="This page is slow, or needs a browser. It can take up to a minute."
          onStop={() => void attempt(() => call('stop', { id: step.work }))}
        />
      </Turn>
    )
  }
  const link = work.link!
  if (!work.next) {
    return (
      <AdForm key="again" step={{ at: 'ad', text: link }} trouble={work.problem} onDone={text => void take(text)} />
    )
  }
  const ways: Record<string, () => void> = {
    show() {
      visit(link)
      setStep({ at: 'ad', text: '', link, opened: true })
    },
    paste: () => setStep({ at: 'ad', text: '', link }),
    again: () => void read(link),
    link: () => setStep({ at: 'ad', text: link }),
    site: () => openSite(link),
  }
  return (
    <Turn key="ways">
      <p>{work.problem}</p>
      <Question field={work.next} trouble={trouble} onAnswer={([way]) => ways[way!]?.()} />
    </Turn>
  )
}

export function useCheckSheet() {
  const { openSheet } = useActions()
  const open = (first: Step, button?: Element) =>
    openSheet(checkTitle, <CheckSheet first={first} />, button, button && 'check')
  return {
    ask: (button?: Element, text = '') => open({ at: 'ad', text }, button),
    show: ({ id }: Work) => open({ at: 'reading', work: id }),
  }
}

export function CheckButton({ floats }: { floats?: boolean }) {
  const { value: start } = useData('start', {})
  const { ask } = useCheckSheet()
  if (!start?.setupDone) return null
  return (
    <GlassAction
      primary
      floats={floats}
      icon="plus"
      label={checkTitle}
      layoutId="check"
      aria-haspopup="dialog"
      onClick={event => ask(event.currentTarget)}
    >
      {floats ? undefined : checkTitle}
    </GlassAction>
  )
}

const looksLikeAJob = (text: string) => /^https?:\/\/\S+$/.test(text) || text.split('\n').length > 5

/** A job that is pasted anywhere on the page can be checked at once. */
export function PastedJobs(): null {
  const { sheet } = useView()
  const { setup } = useRoute()
  const { value: start } = useData('start', {})
  const { ask } = useCheckSheet()
  const take = useEffectEvent((event: ClipboardEvent) => {
    const text = event.clipboardData?.getData('text/plain').trim() ?? ''
    const inField = event.target instanceof Element && event.target.matches('input, textarea')
    if (!inField && !sheet && !setup && start?.setupDone && looksLikeAJob(text)) ask(undefined, text)
  })
  useEffect(() => {
    const listen = (event: ClipboardEvent) => take(event)
    addEventListener('paste', listen)
    return () => removeEventListener('paste', listen)
  }, [])
  return null
}
