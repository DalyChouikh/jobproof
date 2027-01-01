import { useEffect, useRef, useState, type FormEvent, type ReactNode, type RefObject } from 'react'
import { enterPart } from './focus'
import { Action } from './parts'

const slowAfter = 4000

interface TurnProps {
  children: ReactNode
  /** The buttons that stay in view while the rest scrolls. */
  ends?: ReactNode
  onSend?: () => void
}

/** One part of a sheet after another. Each one takes the focus, unless the user is elsewhere. */
export function Turn({ children, ends, onSend }: TurnProps) {
  const box = useRef<HTMLElement>(null)
  useEffect(() => {
    if (document.activeElement?.contains(box.current)) enterPart(box.current!)
  }, [])
  const send = (event: FormEvent) => {
    event.preventDefault()
    onSend!()
  }
  const Box = (onSend ? 'form' : 'div') as 'form'
  return (
    <Box ref={box as RefObject<HTMLFormElement>} className="turn" onSubmit={onSend && send}>
      <div className="body">{children}</div>
      {ends && <div className="ends">{ends}</div>}
    </Box>
  )
}

/** One attempt at a time, so a button that is pressed twice sends once. */
export function useTrouble() {
  const [trouble, setTrouble] = useState('')
  const busy = useRef(false)
  const attempt = async <T,>(work: () => Promise<T>): Promise<T | undefined> => {
    if (busy.current) return
    busy.current = true
    setTrouble('')
    try {
      return await work()
    } catch (problem) {
      setTrouble((problem as Error).message)
    } finally {
      busy.current = false
    }
  }
  return { trouble, attempt }
}

/** What didn't work is said where the user is looking, and not in a note. */
export const Trouble = ({ text }: { text?: string }) =>
  text ? (
    <p className="trouble" role="alert">
      {text}
    </p>
  ) : null

interface BusyProps {
  title: string
  about?: string
  slowly?: string
  onStop: () => void
}

export function Busy({ title, about, slowly, onStop }: BusyProps) {
  const [slow, setSlow] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), slowAfter)
    return () => clearTimeout(timer)
  }, [])
  return (
    <div className="busy" role="status">
      <i className="waits" />
      <span className="words">
        <b>{title}</b>
        {about && <span>{about}</span>}
        {slow && slowly && <span>{slowly}</span>}
      </span>
      <Action onClick={onStop}>Stop</Action>
    </div>
  )
}
