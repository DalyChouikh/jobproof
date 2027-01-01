import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode, type RefObject } from 'react'
import type { Field } from '../api'
import { enterPart } from './focus'
import { Icon } from './icon'
import { Action, Glide, Tick } from './parts'

const slowAfter = 4000
const explained = '  '

interface TurnProps {
  children: ReactNode
  onSend?: () => void
}

/** One part of a sheet after another. Each one takes the focus that the part before it had. */
export function Turn({ children, onSend }: TurnProps) {
  const box = useRef<HTMLElement>(null)
  useEffect(() => {
    if (document.activeElement === document.body) enterPart(box.current!)
  }, [])
  const send = (event: FormEvent) => {
    event.preventDefault()
    onSend!()
  }
  const Box = (onSend ? 'form' : 'div') as 'form'
  return (
    <Box ref={box as RefObject<HTMLFormElement>} className="turn" onSubmit={onSend && send}>
      {children}
    </Box>
  )
}

/** What didn't work is said where the user is looking, and not in a note. */
/** One attempt at a time, so a button that is pressed twice sends once. */
export function useTrouble() {
  const [trouble, setTrouble] = useState('')
  const busy = useRef(false)
  const attempt = async <T,>(work: () => Promise<T>): Promise<T | undefined> => {
    if (busy.current) return
    busy.current = true
    setTrouble('')
    try {
      return await work()
    } catch (problem) {
      setTrouble((problem as Error).message)
    } finally {
      busy.current = false
    }
  }
  return { trouble, attempt }
}

export const Trouble = ({ text }: { text?: string }) =>
  text ? (
    <p className="trouble" role="alert">
      {text}
    </p>
  ) : null

interface BusyProps {
  title: string
  about?: string
  slowly?: string
  onStop: () => void
}

export function Busy({ title, about, slowly, onStop }: BusyProps) {
  const [slow, setSlow] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), slowAfter)
    return () => clearTimeout(timer)
  }, [])
  return (
    <div className="busy" role="status">
      <i className="waits" />
      <span className="words">
        <b>{title}</b>
        {about && <span>{about}</span>}
        {slow && slowly && <span>{slowly}</span>}
      </span>
      <Action onClick={onStop}>Stop</Action>
    </div>
  )
}

interface FieldProps {
  field: Field
  values: string[]
  onChange: (values: string[]) => void
}

function Choices({ field, values, onChange }: FieldProps) {
  const name = useId()
  const toggle = (value: string) => {
    if (!field.many) onChange([value])
    else onChange(values.includes(value) ? values.filter(other => other !== value) : [...values, value])
  }
  return (
    <ul className="options glides">
      <Glide />
      {field.options?.map(({ value, label }) => (
        <li key={value}>
          <label>
            <Words of={label} />
            <input
              type={field.many ? 'checkbox' : 'radio'}
              name={name}
              checked={values.includes(value)}
              onChange={() => toggle(value)}
            />
            <Tick on={values.includes(value)} />
          </label>
        </li>
      ))}
    </ul>
  )
}

function Words({ of: label }: { of: string }) {
  const [name, ...rest] = label.split(explained)
  return (
    <span className="words">
      <b>{name}</b>
      {rest.length > 0 && <span>{rest.join(' ')}</span>}
    </span>
  )
}

const About = ({ field, id }: { field: Field; id?: string }) => (
  <div className="about">
    {id ? <label htmlFor={id}>{field.ask}</label> : <b>{field.ask}</b>}
    {field.hint && <p>{field.hint}</p>}
  </div>
)

const isTyped = ({ options, many }: Field) => !options?.length && !many
const isLong = ({ input }: Field) => input === 'box' || input === 'pages'

export function FieldEditor({ field, values, onChange }: FieldProps) {
  const id = useId()
  if (!isTyped(field)) {
    return (
      <div className="field">
        <About field={field} />
        <Choices field={field} values={values} onChange={onChange} />
      </div>
    )
  }
  const Input = isLong(field) ? 'textarea' : 'input'
  return (
    <div className="field">
      <About field={field} id={id} />
      <Input
        id={id}
        value={values[0] ?? ''}
        placeholder={field.example}
        onChange={(event: { target: { value: string } }) => onChange([event.target.value])}
      />
    </div>
  )
}

interface FormProps {
  fields: Field[]
  done: string
  trouble?: string
  onDone: (answers: string[][]) => void
  onBack?: () => void
}

/** Several questions at once. */
export function Form({ fields, done, trouble, onDone, onBack }: FormProps) {
  const [answers, setAnswers] = useState(() => fields.map(({ picked }) => picked ?? []))
  return (
    <Turn onSend={() => onDone(answers)}>
      {fields.map((field, index) => (
        <FieldEditor
          key={field.ask}
          field={field}
          values={answers[index]!}
          onChange={values => setAnswers(answers.with(index, values))}
        />
      ))}
      <Trouble text={trouble} />
      <div className="ends">
        {onBack && <Action onClick={onBack}>Back</Action>}
        <Action primary type="submit">
          {done}
        </Action>
      </div>
    </Turn>
  )
}

interface QuestionProps {
  field: Field
  trouble?: string
  onAnswer: (values: string[]) => void
  onBack?: () => void
}

/** One question. When the answer is one of a few, choosing it is enough. */
export function Question({ field, trouble, onAnswer, onBack }: QuestionProps) {
  if (isTyped(field) || field.many) {
    return (
      <Form
        fields={[field]}
        done="Continue"
        trouble={trouble}
        onDone={([values]) => onAnswer(values!)}
        onBack={onBack}
      />
    )
  }
  return (
    <>
      <div className="field">
        <About field={field} />
        <ul className="options glides">
          <Glide />
          {field.options!.map(({ value, label }) => (
            <li key={value}>
              <button type="button" aria-pressed={field.picked?.includes(value)} onClick={() => onAnswer([value])}>
                <Words of={label} />
                {field.picked?.includes(value) && <Icon name="check" />}
              </button>
            </li>
          ))}
        </ul>
      </div>
      <Trouble text={trouble} />
      {onBack && (
        <div className="ends">
          <Action onClick={onBack}>Back</Action>
        </div>
      )}
    </>
  )
}
