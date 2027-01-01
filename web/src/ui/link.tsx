import { call } from '../connection'
import { useActions } from '../page'

/** Opens pages in the browser that the user normally uses, which can be another one than this. */
export function useVisit() {
  const { attempt } = useActions()
  return (link: string) => void attempt(call('visit', { link }))
}

export function OutLink({ to }: { to: string }) {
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
      {to.replace(/^https?:\/\/(www\.)?/, '')}
    </a>
  )
}
