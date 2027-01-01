import { materialValues, themeValues, type Material, type Theme } from '../api'
import { useActions, useView } from '../page'
import { canBend } from '../ui/lens'
import { Segments } from '../ui/parts'

const themes: Record<Theme, string> = { system: 'System', light: 'Light', dark: 'Dark' }
const materials: Record<Material, string> = { liquid: 'Liquid', frosted: 'Frosted', solid: 'Solid' }

export const usualGlass: Material = canBend ? 'liquid' : 'frosted'

export function LookSettings() {
  const { look } = useView()
  const { setLook } = useActions()
  return (
    <section className="group" aria-label="Look">
      <div className="fact">
        <b>Light or dark</b>
        <Segments
          name="Light or dark"
          choices={themeValues.map(value => ({ value, label: themes[value] }))}
          value={look.theme}
          onPick={theme => setLook({ ...look, theme })}
        />
      </div>
      <div className="fact">
        <b>Glass</b>
        <Segments
          name="Glass"
          choices={materialValues.map(value => ({
            value,
            label: materials[value],
            off: value === 'liquid' && !canBend,
          }))}
          value={look.glass ?? usualGlass}
          onPick={glass => setLook({ ...look, glass })}
        />
        {!canBend && <span>Only Chrome and Edge can show liquid glass.</span>}
      </div>
    </section>
  )
}
