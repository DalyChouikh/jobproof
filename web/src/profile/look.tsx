import { materialValues, themeValues, type Material, type Theme } from '../api'
import { useData } from '../data'
import { useActions, useView } from '../page'
import { canBend } from '../ui/lens'
import { Segments } from '../ui/parts'

const themes: Record<Theme, string> = { system: 'System', light: 'Light', dark: 'Dark' }
const materials: Record<Material, string> = { liquid: 'Liquid', frosted: 'Frosted', solid: 'Solid' }

export const usualGlass: Material = canBend ? 'liquid' : 'frosted'

/** How the page looks, and where everything is kept. */
export function ThisApp() {
  const { look } = useView()
  const { setLook } = useActions()
  const { value: start } = useData('start', {})
  const { value: profile } = useData('told', {})
  return (
    <>
      <section className="group">
        <div className="aside">
          <b>Light or dark</b>
          <Segments
            name="Light or dark"
            choices={themeValues.map(value => ({ value, label: themes[value] }))}
            value={look.theme}
            onPick={theme => setLook({ ...look, theme })}
          />
        </div>
        <div className="aside">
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
        </div>
        {!canBend && <p className="soft">Only Chrome and Edge can show liquid glass.</p>}
      </section>
      <section className="group">
        <div className="aside">
          <b>Version</b>
          <span>{start?.version}</span>
        </div>
        <div className="aside">
          <b>Your data</b>
          <span className="path">{profile?.folder}</span>
        </div>
      </section>
    </>
  )
}
