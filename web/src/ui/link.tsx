import type { ReactNode } from 'react'
import { call } from '../connection'
import { useActions } from '../page'

/** Opens pages in the browser that the user normally uses, which can be another one than this. */
export function useVisit() {
  const { attempt } = useActions()
  return (link: string) => void attempt(call('visit', { link }))
}

export function OutLink({ to, children }: { to: string; children?: ReactNode }) {
  const visit = useVisit()
  return (
    <a
      href={to}
      rel="noreferrer"
      onClick={event => {
        event.preventDefault()
        visit(to)
      }}
    >
      {children ?? to.replace(/^https?:\/\/(www\.)?/, '')}
    </a>
  )
}
