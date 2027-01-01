import type { Files, Talk, Top } from '../api'
import { call, windowId } from '../connection'
import { useData } from '../data'
import { nameOfJob } from '../jobs/lists'
import { useActions } from '../page'
import { go, type Route } from '../route'
import { Mark } from '../ui/marks'
import { useOnce } from '../ui/once'
import { GlassAction } from '../ui/parts'
import { Screen } from '../ui/screen'
import { TalkTurn, useTalk, type Unsent } from '../ui/talk'
import { Trouble } from '../ui/turn'
import { needOf } from './needs'
import { Remark, Tips } from './remarks'

const TopWritten = ({ top: { headline, summary, by, found } }: { top: Top }) => (
  <section className="made">
    <h2>{headline}</h2>
    <p>{summary}</p>
    {by && <p className="soft">{by} wrote this from your facts.</p>}
    {found.map(finding => (
      <Remark key={finding.why + finding.words} remark={finding} />
    ))}
  </section>
)

const FilesMade = ({ files: { title, about, names, folder, remarks, tips } }: { files: Files }) => (
  <section className="made">
    <Mark of="can_apply" big />
    <h2>{title}</h2>
    <p>{about}</p>
    <ul className="facts">
      <li>
        {names.map(name => (
          <b key={name} className="path">
            {name}
          </b>
        ))}
        <span>{folder}</span>
      </li>
      {remarks.map(text => (
        <li key={text}>{text}</li>
      ))}
    </ul>
    <Tips tips={tips} />
  </section>
)

const unsent = new Map<string, Unsent>()

function unsentFor(place: string): Unsent {
  const known = unsent.get(place) ?? new Map()
  unsent.set(place, known)
  return known
}

interface StepsProps {
  first: Talk
  place: string
  onEnd: (last: Talk) => void
}

function Steps({ first, place, onEnd }: StepsProps) {
  const talk = useTalk(first, onEnd, unsentFor(place))
  const { top, files } = talk
  return (
    <>
      {top && <TopWritten top={top} />}
      {files && <FilesMade files={files} />}
      <TalkTurn talk={talk} />
    </>
  )
}

/** Asks what only the user knows, and makes a resume, a text or its files with it. */
export function Prepare({ route: { tab, job: id, make, text } }: { route: Route }) {
  const { say } = useActions()
  const { value: job } = useData('job', { id: id! })
  const { value: first, problem } = useOnce(() =>
    call('prepare', { job: id!, text: text ?? 0, make: make!, window: windowId }),
  )
  const leave = (written?: number) => go({ tab, job: id, text: written ?? text })
  const end = ({ text: written, said, problem }: Talk) => {
    leave(written)
    const news = problem ?? said
    if (news) say({ text: news })
  }
  return (
    <Screen
      title={job ? `For ${job.title}` : 'For your application'}
      className="asking"
      onClose={leave}
      returnTo={() => needOf(text ?? make!)}
      bar={<GlassAction icon="back" label="Back" onClick={() => leave()} />}
    >
      <div className="page">
        {job && <p className="greeting">{nameOfJob(job)}</p>}
        <Trouble text={problem?.message} />
        {first && <Steps first={first} place={[id, make, text].join()} onEnd={end} />}
      </div>
    </Screen>
  )
}
