import { useRef, type KeyboardEvent } from 'react'
import { Icon } from '../ui/icon'
import { useKeys } from '../ui/keys'
import { Action } from '../ui/parts'
import { useFilter, useList } from './lists'
import { Empty, NoneFits } from './search'
import { Shelves } from './shelves'

function Finder() {
  const { filter, change } = useFilter()
  const field = useRef<HTMLInputElement>(null)
  useKeys(event => {
    if (event.key !== '/') return
    event.preventDefault()
    field.current?.focus()
  })
  const clear = () => {
    change({ words: '' })
    field.current?.focus()
  }
  const press = (event: KeyboardEvent) => {
    if (event.key === 'Enter') field.current?.blur()
    if (event.key !== 'Escape') return
    event.stopPropagation()
    change({ words: '' })
    field.current?.blur()
  }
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

export function Mine() {
  const { all, shelves } = useList()
  const { reset } = useFilter()
  if (!all) return null
  if (!all.length) {
    return (
      <Empty title="No saved jobs yet" text="Check a job, or give one that you found a status, and it appears here." />
    )
  }
  return (
    <>
      <Finder />
      <Shelves shelves={shelves} />
      {!shelves.length && <NoneFits onShowAll={reset} />}
    </>
  )
}
