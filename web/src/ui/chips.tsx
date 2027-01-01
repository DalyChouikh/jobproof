import type { Facet } from '../api'
import { Icon } from './icon'
import { Glide } from './parts'

interface ChipsProps {
  name: string
  facets: Facet[]
  picked: readonly string[]
  onPick: (facet: Facet) => void
}

export const Chips = ({ name, facets, picked, onPick }: ChipsProps) => (
  <ul className="chips glides" aria-label={name}>
    <Glide />
    {facets.map(facet => {
      const on = picked.includes(facet.tag)
      return (
        <li key={facet.tag}>
          <button type="button" className="chip" aria-pressed={on} onClick={() => onPick(facet)}>
            {on && <Icon name="check" size={16} />}
            {facet.label} <span>{facet.jobs}</span>
          </button>
        </li>
      )
    })}
  </ul>
)
