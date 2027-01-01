import type { Talk } from '../api'
import { call } from '../connection'
import { useActions } from '../page'
import { go, routeNow } from '../route'
import { TalkTurns } from '../ui/talk'

interface Change {
  id: string
  title: string
}

/** Asks about one thing that the user told jobproof, and saves the new answer. */
export function useChange() {
  const { openSheet, closeSheet, attempt, say } = useActions()
  return async ({ id, title }: Change) => {
    const talk = await attempt(call('change', { id }))
    if (!talk) return
    const end = ({ said, found }: Talk) => {
      closeSheet()
      if (found) return go({ ...routeNow(), setup: 'findings' })
      if (said) say({ text: said })
    }
    openSheet(title, <TalkTurns first={talk} onEnd={end} />)
  }
}
