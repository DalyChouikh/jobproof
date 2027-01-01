import type { Place } from '../api'
import { call } from '../connection'
import { change, useData } from '../data'
import { useActions } from '../page'
import { useVisit } from '../ui/link'
import { Action, Switch } from '../ui/parts'
import { useAddSite } from './site'

function PlaceRow({ name, link, about, own, on }: Place) {
  const { attempt, say } = useActions()
  const visit = useVisit()
  const turn = (on: boolean) => {
    const turned = (places: Place[]) => places.map(place => (place.name === name ? { ...place, on } : place))
    void attempt(change('places', turned, call('turnPlace', { name, on })))
  }
  const remove = async () => {
    const said = await attempt(call('dropPlace', { name }))
    if (said) say({ ...said, actions: [{ label: 'Undo', act: () => void attempt(call('keepPlace', {})) }] })
  }
  return (
    <li>
      <span className="words">
        <b>{name}</b>
        <span>{about}</span>
      </span>
      {link && <Action flat icon="out" label={`Open ${name}`} onClick={() => visit(link)} />}
      {own && <Action flat icon="close" label={`Remove ${name}`} onClick={() => void remove()} />}
      <Switch on={on} label={`Look in ${name}`} onChange={turn} />
    </li>
  )
}

/** The list of sites that a search looks in. */
export function JobSites() {
  const { value: places } = useData('places', {})
  const addSite = useAddSite()
  return (
    <section className="group" aria-label="Job sites">
      <div className="fact aside">
        <div>
          <b>Job sites I look in</b>
          <span>A site is asked only when it has jobs for the countries you want.</span>
        </div>
        <Action aria-haspopup="dialog" onClick={({ currentTarget }) => addSite(currentTarget)}>
          Add
        </Action>
      </div>
      <ul className="places">
        {places?.map(place => (
          <PlaceRow key={place.name} {...place} />
        ))}
      </ul>
    </section>
  )
}
