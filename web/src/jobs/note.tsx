import { useCallback } from 'react'
import type { Decided, Field } from '../api'
import { call } from '../connection'
import { useActions, type Note } from '../page'
import { Form } from '../ui/fields'
import { useTrouble } from '../ui/turn'

/** Tells the user what was saved, with a way to take it back. */
export function useSaved() {
  const { attempt, say } = useActions()
  return useCallback(
    (text: string, { undo }: Decided, more: Note['actions'] = []) => {
      const takeBack = () => void attempt(call('undo', { undo }))
      say({ text, actions: [...more, { label: 'Undo', act: takeBack }] })
    },
    [attempt, say],
  )
}

const question = (about: string): Field => ({
  ask: 'What do you want to remember?',
  hint: about,
  example: 'Sent through their site',
  input: 'box',
})

function NoteSheet({ ids, about }: { ids: number[]; about: string }) {
  const { closeSheet } = useActions()
  const { trouble, attempt } = useTrouble()
  const saved = useSaved()
  const save = async ([[text = ''] = []]: string[][]) => {
    const done = await attempt(() => call('addNote', { ids, text }))
    if (!done) return
    closeSheet()
    saved('Note saved.', done)
  }
  return <Form fields={[question(about)]} done="Save" trouble={trouble} onDone={answers => void save(answers)} />
}

export function useAskNote() {
  const { openSheet } = useActions()
  return useCallback(
    (ids: number[], about: string, button?: Element) =>
      openSheet('Note', <NoteSheet ids={ids} about={about} />, button),
    [openSheet],
  )
}
