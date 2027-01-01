import { useEffect, useEffectEvent } from 'react'

const typing = 'input, textarea, select'

export function useKeys(press: (event: KeyboardEvent) => void): void {
  const onPress = useEffectEvent(press)
  useEffect(() => {
    const listen = (event: KeyboardEvent) => {
      const inField = event.target instanceof Element && event.target.matches(typing)
      const plain = !event.ctrlKey && !event.metaKey && !event.altKey
      if (plain && (!inField || event.key === 'Escape')) onPress(event)
    }
    addEventListener('keydown', listen)
    return () => removeEventListener('keydown', listen)
  }, [])
}
