import type { Job, Need } from '../api'
import { call } from '../connection'
import { useData } from '../data'
import { useActions } from '../page'
import { go, useRoute } from '../route'
import { Icon } from '../ui/icon'
import { Glide } from '../ui/parts'

/** The row of one thing that a job needs, or else the job itself. */
export const needOf = (place: string | number) =>
  document.querySelector<HTMLElement>(`[data-need="${place}"]`) ?? document.querySelector<HTMLElement>('.paper .scroll')

const isFirst = ({ make, ready, now }: Need) => make === 'resume' || ready || now

function NeedRow({ need: { make, text, name, note, why, ready, now }, onOpen }: { need: Need; onOpen: () => void }) {
  const isText = make !== 'resume'
  return (
    <li>
      <button type="button" className="face" data-need={text ?? make} onClick={onOpen}>
        <span className="words whole">
          <b>{name}</b>
          {note && !(now && isText) && <span>{note}</span>}
          {why && <span>{why}</span>}
        </span>
        <Icon name={ready || !isText ? 'next' : 'plus'} />
      </button>
    </li>
  )
}

/** What the application can need: a resume, texts, and what is written already. */
export function Needs({ job: { id, link } }: { job: Job }) {
  const { tab } = useRoute()
  const { attempt } = useActions()
  const { value: needs, problem } = useData('needs', id ? { id } : { link })
  if (!needs) return problem ? <p>{problem.message}</p> : null
  const open = async ({ text, make }: Need) => {
    const job = id ?? (await attempt(call('prepareLead', { link: link! })))?.id
    if (job) go({ tab, job, ...(text ? { text } : { make }) })
  }
  return (
    <ul className="list glides">
      <Glide />
      {needs
        .toSorted((a, b) => Number(isFirst(b)) - Number(isFirst(a)))
        .map(need => (
          <NeedRow key={need.text ?? need.make} need={need} onOpen={() => void open(need)} />
        ))}
    </ul>
  )
}
