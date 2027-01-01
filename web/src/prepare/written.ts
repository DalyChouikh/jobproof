import { useEffect, useRef, useState } from 'react'
import type { Text, TextID } from '../api'
import { call } from '../connection'
import { refresh } from '../data'

const pause = 600

/** A text that is saved and checked whenever the user stops typing. */
export function useWritten(at: TextID, first: Text) {
  const [checked, setChecked] = useState(first)
  const [draft, setDraft] = useState({ subject: first.subject, body: first.text })
  const [trouble, setTrouble] = useState('')
  const [saved, setSaved] = useState(true)
  const unsaved = useRef<typeof draft>(undefined)
  const line = useRef(Promise.resolve(true))

  const inLine = (ask: () => Promise<Text>) => {
    line.current = line.current.then(async () => {
      try {
        setChecked(await ask())
        setTrouble('')
        return true
      } catch (problem) {
        setTrouble((problem as Error).message)
        return false
      }
    })
    return line.current
  }
  /** Returns false when the text couldn't be saved. */
  const save = async () => {
    const now = unsaved.current
    if (!now) return line.current
    unsaved.current = undefined
    const saved = await inLine(() => call('saveText', { ...at, ...now }))
    if (!saved) unsaved.current ??= now
    setSaved(!unsaved.current)
    return saved
  }
  useEffect(() => {
    if (!unsaved.current) return
    const timer = setTimeout(save, pause)
    return () => clearTimeout(timer)
  }, [draft])
  useEffect(() => {
    const leave = () => void save()
    addEventListener('pagehide', leave)
    return () => {
      removeEventListener('pagehide', leave)
      void save().then(() => refresh('needs'))
    }
  }, [])

  return {
    ...checked,
    ...draft,
    trouble,
    saved,
    save,
    change(part: Partial<typeof draft>) {
      unsaved.current = { ...draft, ...part }
      setDraft(unsaved.current)
      setSaved(false)
    },
    async confirm(words: string) {
      if (await save()) await inLine(() => call('confirmWords', { ...at, words }))
    },
  }
}
