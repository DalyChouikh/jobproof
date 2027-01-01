import { useRef, useState, type KeyboardEvent } from 'react'
import type { Matches, Option } from '../api'
import { Icon } from './icon'
import { nameOf, pickedFirst, toggled, Words, type EditorProps, type Find } from './options'
import { Glide, Tick } from './parts'

interface Row extends Option {
  isNew?: boolean
}

const same = (one: string, other: string) => one.toLowerCase() === other.trim().toLowerCase()

function rowsFor(words: string, matches: Matches, own: string[]): Row[] {
  const text = words.trim()
  const mine = own.filter(value => value.toLowerCase().includes(text.toLowerCase()))
  const rows: Row[] = [...mine.map(value => ({ value, label: value })), ...matches.options]
  if (matches.new && !mine.some(value => same(value, text))) {
    rows.push({ value: text, label: `Add “${text}”`, isNew: true })
  }
  return rows
}

/** A long list with a line to search in it, or to add what isn't there. */
export function Picker({ id, field, values, onChange, find }: EditorProps & { find: Find }) {
  const { options = [], many, add } = field
  const [everything] = useState(() => pickedFirst(field))
  const [added, setAdded] = useState<string[]>([])
  const [words, setWords] = useState('')
  const [matches, setMatches] = useState<Matches>()
  const [at, setAt] = useState(-1)
  const list = useRef<HTMLUListElement>(null)
  const newest = useRef(0)

  const own = [...added, ...everything.filter(row => !options.includes(row)).map(({ value }) => value)]
  const all: Row[] = [...added.map(value => ({ value, label: value })), ...everything]
  const rows = matches ? rowsFor(words, matches, own) : all
  const rowId = (index: number) => `${id}-${index}`

  const search = async (text: string) => {
    const turn = ++newest.current
    setWords(text)
    setAt(-1)
    const found = text.trim() ? await find(text).catch(() => undefined) : undefined
    if (turn === newest.current) setMatches(found)
  }
  const take = ({ value, isNew }: Row) => {
    if (!many) return onChange([value])
    if (isNew) setAdded([value, ...added])
    onChange(toggled(values, value))
    if (words) void search('')
  }
  const takeFirst = async () => {
    const [first] = rowsFor(words, await find(words), own)
    if (first) take(first)
  }
  const move = (by: number) => {
    const next = at < 0 && by < 0 ? rows.length - 1 : (at + by + rows.length) % rows.length
    setAt(next)
    list.current?.children[next + 1]?.scrollIntoView({ block: 'nearest' })
  }
  const press = (event: KeyboardEvent) => {
    const keys: Record<string, (() => void) | false> = {
      ArrowDown: rows.length > 0 && (() => move(1)),
      ArrowUp: rows.length > 0 && (() => move(-1)),
      Enter: at >= 0 ? () => take(rows[at]!) : !!words.trim() && (() => void takeFirst()),
      Escape: !!words && (() => void search('')),
    }
    const act = keys[event.key]
    if (!act) return
    event.preventDefault()
    event.stopPropagation()
    act()
  }

  const chosen = all.filter(({ value }) => values.includes(value)).map(nameOf)
  return (
    <>
      <div className="finder">
        <Icon name="find" />
        <input
          id={id}
          role="combobox"
          aria-expanded="true"
          aria-controls={`${id}-list`}
          aria-activedescendant={at >= 0 ? rowId(at) : undefined}
          autoComplete="off"
          placeholder={add ? 'Search, or add your own' : 'Search'}
          value={words}
          onChange={event => void search(event.target.value)}
          onKeyDown={press}
        />
      </div>
      <ul ref={list} id={`${id}-list`} role="listbox" aria-multiselectable={many} className="options glides long">
        <Glide />
        {rows.map((row, index) => (
          <li
            key={row.value}
            id={rowId(index)}
            role="option"
            aria-selected={values.includes(row.value)}
            data-at={index === at || undefined}
            onClick={() => take(row)}
          >
            {row.isNew && <Icon name="plus" size={24} />}
            <Words of={row.label} />
            {many && !row.isNew && <Tick on={values.includes(row.value)} />}
            {!many && values.includes(row.value) && <Icon name="check" />}
          </li>
        ))}
      </ul>
      {!rows.length && (
        <p className="soft">{words ? 'Nothing matches.' : 'Nothing here yet. Type one above, then press Enter.'}</p>
      )}
      {many && chosen.length > 0 && (
        <p className="soft chosen" role="status">
          Chosen: {chosen.join(', ')}
        </p>
      )}
    </>
  )
}
