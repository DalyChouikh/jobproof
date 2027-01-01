import { useEffect, useRef, useState } from 'react'
import type { AIProgram, AIs, Model } from '../api'
import { call } from '../connection'
import { useActions } from '../page'

/** Kept while the page is open, because asking the programs takes some seconds. */
let known: AIs | undefined

const withModel = (programs: AIProgram[], id: string, model?: Model) =>
  programs.map(program => (program.id === id && model ? { ...program, model } : program))

const modelOf = ({ use, programs }: AIs) => programs.find(({ id }) => id === use)?.model

/** The AI programs that jobproof works with, and the one that the user chose. */
export function useAIs() {
  const { attempt } = useActions()
  const [ais, setAIs] = useState(known)
  const [looking, setLooking] = useState(true)
  const choices = useRef(0)

  const show = (next: AIs) => setAIs((known = next))
  const look = async () => {
    const before = choices.current
    setLooking(true)
    const found = await attempt(call('programs', { look: true }))
    setLooking(false)
    if (!found) return
    if (known && before !== choices.current) {
      const { use, always } = known
      show({ use, always, programs: withModel(found.programs, use, modelOf(known)) })
    } else show(found)
    return found.programs
  }
  const choose = async (id: string, always: boolean, model?: Model) => {
    const turn = ++choices.current
    const before = known!
    show({ use: id, always, programs: withModel(before.programs, id, model) })
    const saved = await attempt(call('chooseAI', { id, always, model: modelOf(known!)?.id ?? '' }))
    if (!saved && turn === choices.current) show(before)
  }
  useEffect(() => {
    if (!known) void attempt(call('programs', { look: false })).then(quick => quick && !known && show(quick))
    void look()
  }, [])
  return { ais, looking, look, choose }
}
