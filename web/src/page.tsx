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
import type { Look } from './api'
import { call } from './connection'
import type { Filter } from './jobs/lists'
import type { Tab } from './route'

export interface Note {
  text: string
  actions?: { label: string; act: () => void }[]
  /** It waits for an answer instead of going away. */
  stays?: boolean
  /** It isn't an answer to what the user just did. */
  news?: boolean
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
  filters: Partial<Record<Tab, Filter>>
}

interface Actions {
  setLook: (look: Look) => void
  openSheet: (title: string, body: ReactNode, button?: Element, shared?: string) => void
  closeSheet: () => void
  /** Answers the user at once. Nothing to say closes the note that is open. */
  say: (note: Note | null) => void
  /** Tells news, once the user has had time to read the last answer. */
  tell: (news: Note) => void
  attempt: <T>(work: Promise<T>) => Promise<T | undefined>
  setPicks: Dispatch<SetStateAction<string[] | null>>
  setFilters: Dispatch<SetStateAction<Partial<Record<Tab, Filter>>>>
}

const staysLast = (a: Note, b: Note) => Number(a.stays ?? false) - Number(b.stays ?? false)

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
  const [[note = null], setNotes] = useState<Note[]>([])
  const [picks, setPicks] = useState<string[] | null>(null)
  const [filters, setFilters] = useState<Partial<Record<Tab, Filter>>>({})

  const actions = useMemo<Actions>(() => {
    const say: Actions['say'] = note =>
      setNotes(notes => (note ? [note, ...notes.filter(({ news }) => news)] : notes.slice(1)))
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
      tell: news => setNotes(notes => [...notes, { ...news, news: true }].sort(staysLast)),
      attempt,
      setPicks,
      setFilters,
    }
  }, [])
  const view = useMemo(() => ({ look, sheet, note, picks, filters }), [look, sheet, note, picks, filters])
  return (
    <ActionsContext value={actions}>
      <ViewContext value={view}>{children}</ViewContext>
    </ActionsContext>
  )
}
