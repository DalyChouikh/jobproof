import type { Site, Work } from '../api'
import { call } from '../connection'
import { useActions } from '../page'
import { Icon } from '../ui/icon'
import { Action } from '../ui/parts'

function SiteLine({ name, done, jobs, whySlow, whyMissing }: Site) {
  return (
    <li>
      {done ? <Icon name={whyMissing ? 'more' : 'check'} size={24} /> : <i className="waits" />}
      <span className="words">
        <b>{name}</b>
        {(whyMissing || (!done && whySlow)) && <span>{whyMissing || whySlow}</span>}
      </span>
      {done && (jobs > 0 || !whyMissing) && <span className="numbers">{jobs}</span>}
    </li>
  )
}

export const SiteList = ({ sites }: { sites: Site[] }) => (
  <ul className="sites">
    {sites.map(site => (
      <SiteLine key={site.name} {...site} />
    ))}
  </ul>
)

export function Progress({ work }: { work: Work }) {
  const { attempt } = useActions()
  const done = work.sites.filter(site => site.done).length
  const all = work.sites.length
  return (
    <section className="group progress" aria-label="Search">
      <header>
        <div role="status">
          <h4>{all && done === all ? 'Checking each job against your profile' : 'Looking for jobs that fit you'}</h4>
          {all > 0 && (
            <p>
              {done} of {all} sites answered
            </p>
          )}
        </div>
        <Action onClick={() => attempt(call('stop', { id: work.id }))}>Stop</Action>
      </header>
      <SiteList sites={work.sites} />
    </section>
  )
}
