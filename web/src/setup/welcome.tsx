import { Mark } from '../ui/marks'
import { Action } from '../ui/parts'
import { Turn } from '../ui/turn'

const parts = [
  { name: 'Your resume', about: 'I read it on this computer, so that you type less.' },
  { name: 'The job you want', about: 'Kind of work, places, dates and pay.' },
  { name: 'About you', about: 'What ads ask for, such as languages and a degree.' },
  { name: 'AI', about: 'Only if you want one to read ads too.' },
]

/** What jobproof does, and what it asks before that. */
export const Welcome = ({ again, onStart }: { again: boolean; onStart: () => void }) => (
  <Turn
    ends={
      <>
        <span className="tally">
          {again ? 'Your answers are filled in already.' : 'Everything stays on this computer.'}
        </span>
        <Action primary onClick={onStart}>
          Start
        </Action>
      </>
    }
  >
    <header>
      <h1>Can I really apply?</h1>
      <p>I read the whole ad, and show you the sentence that decides it.</p>
    </header>
    <figure className="sample">
      <blockquote>
        You join our backend team in Berlin for six months.{' '}
        <mark data-on>You are enrolled at a university during the whole internship.</mark> We speak English at work.
      </blockquote>
      <figcaption>
        <Mark of="can_apply" big />
        <span className="words">
          <b>You can apply</b>
          <span>You study until September 2027.</span>
        </span>
      </figcaption>
    </figure>
    <section>
      <h4>First, I ask you a few things</h4>
      <ol className="parts-ahead">
        {parts.map(({ name, about }) => (
          <li key={name}>
            <b>{name}</b>
            <span>{about}</span>
          </li>
        ))}
      </ol>
    </section>
  </Turn>
)
