import type { Start } from '../api'
import { call } from '../connection'
import { refresh, useData } from '../data'
import { useActions } from '../page'
import { Action } from '../ui/parts'
import { TalkTurns } from '../ui/talk'

/** Asks which AI reads the jobs, and goes on with the one that the user chose. */
export function useChooseAI() {
  const { openSheet, closeSheet, attempt, say } = useActions()
  return async (button: Element, goOn?: () => void) => {
    const talk = await attempt(call('askAI', {}))
    if (!talk) return
    const end = async (said: string) => {
      closeSheet()
      say({ text: said })
      refresh('start')
      if (goOn && (await attempt(call('start', {})))?.ai) goOn()
    }
    openSheet('Full check with AI', <TalkTurns first={talk} onEnd={said => void end(said)} />, button)
  }
}

function whoReads(ai: Start['ai']): string {
  if (!ai) return 'Nobody, only quick checks.'
  return ai.always ? `${ai.name} reads every job you check.` : `${ai.name} reads a job when you ask for it.`
}

export function AISettings() {
  const { value: start } = useData('start', {})
  const choose = useChooseAI()
  if (!start?.setupDone) return null
  return (
    <section className="group" aria-label="AI">
      <div className="fact aside">
        <div>
          <b>Who reads the ads in full</b>
          <span>{whoReads(start.ai)}</span>
        </div>
        <Action aria-haspopup="dialog" onClick={event => void choose(event.currentTarget)}>
          Change
        </Action>
      </div>
    </section>
  )
}
