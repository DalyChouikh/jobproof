import {
  createContext,
  useContext,
  useMemo,
  useState,
  type Context,
  type Dispatch,
  type ReactNode,
  type SetStateAction,
} from 'react'
import type { Level, Look } from './api'
import { levelValues } from './api'
import { call } from './connection'

export interface Note {
  text: string
  actions?: { label: string; act: () => void }[]
  /** It waits for an answer instead of going away. */
  stays?: boolean
}

export interface OpenSheet {
  title: string
  body: ReactNode
  from?: DOMRect
  /** The name of a button that turns into the sheet. */
  shared?: string
}

interface View {
  look: Look
  sheet: OpenSheet | null
  note: Note | null
  /** The keys of the jobs that are ticked; null when the user isn't choosing any. */
  picks: string[] | null
  levels: readonly Level[]
}

interface Actions {
  setLook: (look: Look) => void
  openSheet: (title: string, body: ReactNode, button?: Element, shared?: string) => void
  closeSheet: () => void
  say: (note: Note | null) => void
  attempt: <T>(work: Promise<T>) => Promise<T | undefined>
  setPicks: Dispatch<SetStateAction<string[] | null>>
  setLevels: (levels: readonly Level[]) => void
}

const ViewContext = createContext<View | null>(null)
const ActionsContext = createContext<Actions | null>(null)

function useInside<T>(context: Context<T | null>): T {
  const value = useContext(context)
  if (!value) throw new Error('only works inside a PageProvider')
  return value
}

export const useView = () => useInside(ViewContext)

/** These stay the same, so a long list isn't drawn again when a sheet opens. */
export const useActions = () => useInside(ActionsContext)

export function PageProvider({ look: saved, children }: { look: Look; children: ReactNode }) {
  const [look, setLook] = useState(saved)
  const [sheet, setSheet] = useState<OpenSheet | null>(null)
  const [note, say] = useState<Note | null>(null)
  const [picks, setPicks] = useState<string[] | null>(null)
  const [levels, setLevels] = useState<readonly Level[]>(levelValues)

  const actions = useMemo<Actions>(() => {
    const attempt: Actions['attempt'] = async work => {
      try {
        return await work
      } catch (problem) {
        say({ text: (problem as Error).message })
      }
    }
    return {
      setLook(next) {
        setLook(next)
        void attempt(call('saveLook', next))
      },
      openSheet: (title, body, button, shared) =>
        setSheet({ title, body, from: button?.getBoundingClientRect(), shared }),
      closeSheet: () => setSheet(null),
      say,
      attempt,
      setPicks,
      setLevels,
    }
  }, [])
  const view = useMemo(() => ({ look, sheet, note, picks, levels }), [look, sheet, note, picks, levels])
  return (
    <ActionsContext value={actions}>
      <ViewContext value={view}>{children}</ViewContext>
    </ActionsContext>
  )
}
