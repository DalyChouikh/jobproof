import type { RefObject } from 'react'
import type { Remark } from '../api'

export interface Place {
  start: number
  end: number
  nth: number
  fix: boolean
}

function indexOf(text: string, words: string): number {
  const exact = text.indexOf(words)
  return exact >= 0 ? exact : text.toLowerCase().indexOf(words.toLowerCase())
}

/** Where the words of each remark are now, from top to bottom. Words that the user changed are nowhere. */
export function placesIn(text: string, found: Remark[]): Place[] {
  return found
    .flatMap(({ words, fix }, nth) => {
      const start = words ? indexOf(text, words) : -1
      return start < 0 ? [] : [{ start, end: start + words!.length, nth, fix }]
    })
    .sort((a, b) => a.start - b.start)
}

function runsOf(text: string, places: Place[]) {
  const cuts = [...new Set([0, text.length, ...places.flatMap(({ start, end }) => [start, end])])].sort((a, b) => a - b)
  return cuts.slice(1).map((end, index) => {
    const start = cuts[index]!
    return { text: text.slice(start, end), marks: places.filter(place => place.start <= start && place.end >= end) }
  })
}

interface EditorProps {
  label: string
  text: string
  places: Place[]
  field: RefObject<HTMLTextAreaElement | null>
  onChange: (text: string) => void
}

/** A text field can't underline words, so the same text lies under it and carries the lines. */
export function Editor({ label, text, places, field, onChange }: EditorProps) {
  const started = new Set<number>()
  return (
    <div className="editor">
      <div aria-hidden="true">
        {runsOf(text, places).map(({ text, marks }, index) => {
          if (!marks.length) return text
          const starts = marks.filter(({ nth }) => !started.has(nth)).map(({ nth }) => nth)
          starts.forEach(nth => started.add(nth))
          return (
            <u key={index} data-starts={starts.join(' ')} data-fix={marks.some(({ fix }) => fix) || undefined}>
              {text}
            </u>
          )
        })}
        {'\n'}
      </div>
      <textarea ref={field} aria-label={label} value={text} onChange={event => onChange(event.target.value)} />
    </div>
  )
}
