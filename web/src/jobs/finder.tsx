import { useRef, type KeyboardEvent } from 'react'
import { Icon } from '../ui/icon'
import { takeKey, useKeys } from '../ui/keys'
import { Action } from '../ui/parts'
import { useFilter } from './lists'

export function Finder() {
  const { filter, change } = useFilter()
  const field = useRef<HTMLInputElement>(null)
  useKeys({ '/': () => field.current?.focus() })
  const clear = () => {
    change({ words: '' })
    field.current?.focus()
  }
  const leave = () => field.current?.blur()
  const press = (event: KeyboardEvent) =>
    takeKey(event, {
      Enter: leave,
      Escape() {
        change({ words: '' })
        leave()
      },
    })
  return (
    <div className="finder" role="search">
      <Icon name="find" />
      <input
        ref={field}
        aria-label="Search your jobs"
        placeholder="Title, company or place"
        enterKeyHint="search"
        value={filter.words}
        onChange={event => change({ words: event.target.value })}
        onKeyDown={press}
      />
      {filter.words && <Action flat icon="close" label="Clear" onClick={clear} />}
    </div>
  )
}
