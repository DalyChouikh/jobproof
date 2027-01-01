import { useRef, useState, type CSSProperties, type KeyboardEvent } from 'react'
import type { Matches, Option } from '../api'
import { Icon } from './icon'
import { takeKey } from './keys'
import { pickedFirst, toggled, Words, type EditorProps, type Find } from './options'
import { Pager } from './pager'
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

interface PickerProps extends EditorProps {
  find: Find
  /** Without it, the list scrolls. */
  perPage?: number
}

/** A long list with a line to search in it, or to add what isn't there. */
export function Picker({ id, field, values, onChange, find, perPage = Infinity }: PickerProps) {
  const { options = [], many, add } = field
  const [everything] = useState(() => pickedFirst(field))
  const [added, setAdded] = useState<string[]>([])
  const [words, setWords] = useState('')
  const [matches, setMatches] = useState<Matches>()
  const [at, setAt] = useState(-1)
  const [page, setPage] = useState(0)
  const [height, setHeight] = useState<number>()
  const list = useRef<HTMLUListElement>(null)
  const newest = useRef(0)

  const own = [...added, ...everything.filter(row => !options.includes(row)).map(({ value }) => value)]
  const all: Row[] = [...added.map(value => ({ value, label: value })), ...everything]
  const rows = matches ? rowsFor(words, matches, own) : all
  const pages = Math.max(1, Math.ceil(rows.length / perPage))
  const start = page && page * perPage
  const rowId = (index: number) => `${id}-${index}`

  const keepHeight = () => height === undefined && setHeight(list.current!.scrollHeight)
  const turn = (next: number) => {
    keepHeight()
    setPage(next)
    setAt(-1)
  }
  const search = async (text: string) => {
    const asked = ++newest.current
    keepHeight()
    setWords(text)
    setAt(-1)
    const found = text.trim() ? await find(text).catch(() => undefined) : undefined
    if (asked !== newest.current) return
    setMatches(found)
    setPage(0)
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
    const onPage = Math.floor(next / perPage)
    if (onPage !== page) turn(onPage)
    setAt(next)
    list.current?.children[next + 1]?.scrollIntoView({ block: 'nearest' })
  }
  const press = (event: KeyboardEvent) =>
    takeKey(event, {
      ArrowDown: rows.length > 0 && (() => move(1)),
      ArrowUp: rows.length > 0 && (() => move(-1)),
      Enter: at >= 0 ? () => take(rows[at]!) : !!words.trim() && (() => void takeFirst()),
      Escape: !!words && (() => void search('')),
    })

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
      {!rows.length && (
        <p className="soft">{words ? 'Nothing matches.' : 'Nothing here yet. Type one above, then press Enter.'}</p>
      )}
      <ul
        ref={list}
        id={`${id}-list`}
        role="listbox"
        aria-multiselectable={many}
        className="options glides long"
        style={{ '--kept': height && `${height}px` } as CSSProperties}
      >
        <Glide />
        {rows.slice(start, start + perPage).map((row, nth) => (
          <li
            key={row.value}
            id={rowId(start + nth)}
            role="option"
            aria-selected={values.includes(row.value)}
            data-at={start + nth === at || undefined}
            onClick={() => take(row)}
          >
            {row.isNew && <Icon name="plus" size={24} />}
            <Words of={row.label} />
            {many && !row.isNew && <Tick on={values.includes(row.value)} />}
            {!many && values.includes(row.value) && <Icon name="check" />}
          </li>
        ))}
      </ul>
      <Pager page={page} pages={pages} always={all.length > perPage} onTurn={turn} />
    </>
  )
}
