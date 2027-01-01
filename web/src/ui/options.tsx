import { useId } from 'react'
import type { Field, Matches, Option } from '../api'
import { Icon } from './icon'
import { Glide, Tick } from './parts'

/** Finds the options of a question by any of their names. */
export type Find = (words: string) => Promise<Matches>

export interface EditorProps {
  id: string
  field: Field
  values: string[]
  onChange: (values: string[]) => void
  find?: Find
}

const explained = '  '

/** The name of an option without its explanation. */
export const nameIn = (label: string) => label.split(explained)[0]!

export function Words({ of: label }: { of: string }) {
  const [name, ...rest] = label.split(explained)
  return (
    <span className="words">
      <b>{name}</b>
      {rest.length > 0 && <span>{rest.join(' ')}</span>}
    </span>
  )
}

/** Finds options that the page has already. */
export const findIn =
  (options: Option[]): Find =>
  async words => ({
    options: options.filter(({ label }) => label.toLowerCase().includes(words.trim().toLowerCase())),
    new: false,
  })

export const toggled = (values: string[], value: string) =>
  values.includes(value) ? values.filter(other => other !== value) : [...values, value]

export const pathEnd = (path: string) => path.split(/[\\/]/).findLast(Boolean) ?? path

/** What was picked before comes first. It may not be one of the options. */
export function pickedFirst({ options = [], picked = [] }: Field, labelOf = (value: string) => value): Option[] {
  const known = (value: string) => options.some(option => option.value === value)
  const isPicked = ({ value }: Option) => picked.includes(value)
  return [
    ...picked.filter(value => value && !known(value)).map(value => ({ value, label: labelOf(value) })),
    ...options.filter(isPicked),
    ...options.filter(option => !isPicked(option)),
  ]
}

interface ChoicesProps {
  options: Option[]
  many?: boolean
  values: string[]
  onChange: (values: string[]) => void
}

export function Choices({ options, many, values, onChange }: ChoicesProps) {
  const name = useId()
  return (
    <ul className="options glides">
      <Glide />
      {options.map(({ value, label }) => (
        <li key={value}>
          <label>
            <Words of={label} />
            <input
              type={many ? 'checkbox' : 'radio'}
              name={name}
              checked={values.includes(value)}
              onChange={() => onChange(many ? toggled(values, value) : [value])}
            />
            <Tick on={values.includes(value)} />
          </label>
        </li>
      ))}
    </ul>
  )
}

/** Choosing is the answer, so each option is a button. */
export const Answers = ({ options, values, onChange }: ChoicesProps) => (
  <ul className="options answers glides">
    <Glide />
    {options.map(({ value, label }) => (
      <li key={value}>
        <button type="button" aria-pressed={values.includes(value)} onClick={() => onChange([value])}>
          <Words of={label} />
          <Icon name={values.includes(value) ? 'check' : 'next'} />
        </button>
      </li>
    ))}
  </ul>
)
