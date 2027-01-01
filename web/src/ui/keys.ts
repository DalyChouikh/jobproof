import { useEffect, useEffectEvent } from 'react'

const typing = 'input, textarea, select'

/** What a key does now, or false when another part of the page may take it. */
export type Keys = Record<string, (() => void) | false | undefined>

/** A key does one thing: whoever takes it first keeps it from everybody else. */
export function takeKey(event: Pick<KeyboardEvent, 'key' | 'preventDefault'>, keys: Keys): boolean {
  const act = keys[event.key]
  if (!act) return false
  event.preventDefault()
  act()
  return true
}

export function useKeys(keys: Keys): void {
  const press = useEffectEvent((event: KeyboardEvent) => takeKey(event, keys))
  useEffect(() => {
    const listen = (event: KeyboardEvent) => {
      const inField = event.target instanceof Element && event.target.matches(typing)
      const plain = !event.ctrlKey && !event.metaKey && !event.altKey
      if (plain && !event.defaultPrevented && (!inField || event.key === 'Escape')) press(event)
    }
    addEventListener('keydown', listen)
    return () => removeEventListener('keydown', listen)
  }, [])
}
