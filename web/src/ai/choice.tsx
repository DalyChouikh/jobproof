import { AnimatePresence, motion } from 'motion/react'
import { useState, type ReactNode } from 'react'
import type { AIModel, AIProgram } from '../api'
import { call } from '../connection'
import { Question } from '../ui/fields'
import { Icon } from '../ui/icon'
import { findIn, nameIn } from '../ui/options'
import { Action, Glide, Segments, Tick } from '../ui/parts'
import { Trouble, Turn, useTrouble } from '../ui/turn'
import { useAIs } from './ais'
import { Steps } from './steps'

const modelsPerPage = 6

const times = [
  { value: 'asked', label: 'When I ask' },
  { value: 'always', label: 'After every check' },
] as const

function Test({ id, model }: AIModel) {
  const [busy, setBusy] = useState(false)
  const [said, setSaid] = useState('')
  const { trouble, attempt } = useTrouble()
  const test = async () => {
    setBusy(true)
    setSaid('')
    setSaid((await attempt(() => call('tryAI', { id, model })))?.text ?? '')
    setBusy(false)
  }
  return (
    <>
      <div className="aside">
        <span role="status">{said || (busy ? 'Waiting for its answer…' : 'Does it work?')}</span>
        <Action disabled={busy} onClick={() => void test()}>
          Test it
        </Action>
      </div>
      <Trouble text={trouble} />
    </>
  )
}

interface SettingsProps {
  program: AIProgram
  always: boolean
  onModel: () => void
  onAlways: (always: boolean) => void
}

/** How the chosen program works for the user. */
const Settings = ({ program: { id, model, askModel, caution }, always, onModel, onAlways }: SettingsProps) => (
  <motion.div
    className="chosen"
    initial={{ height: 0, opacity: 0 }}
    animate={{ height: 'auto', opacity: 1 }}
    exit={{ height: 0, opacity: 0 }}
  >
    <div>
      <div className="aside">
        <span>Model</span>
        {askModel!.options!.length > 1 ? (
          <Action onClick={onModel}>
            {model.name}
            <Icon name="next" size={16} />
          </Action>
        ) : (
          <b>{model.name}</b>
        )}
      </div>
      <div className="aside">
        <span>Reads an ad</span>
        <Segments
          name="Reads an ad"
          choices={[...times]}
          value={always ? 'always' : 'asked'}
          onPick={time => onAlways(time === 'always')}
        />
      </div>
      <Test key={model.id} id={id} model={model.id} />
      {caution && <p className="soft">{caution}</p>}
    </div>
  </motion.div>
)

interface AIChoiceProps {
  /** Stands above the programs. */
  children?: ReactNode
  /** The user came to let an AI read something. */
  needed?: boolean
  ends?: (use: string) => ReactNode
}

export const whatItGets =
  'An AI reads an ad more closely than my quick check. It gets the ad and nothing about you, under your own account.'

/** Which AI program reads the ads, with which model, and how to get one. */
export function AIChoice({ children, needed, ends }: AIChoiceProps) {
  const { ais, looking, look, choose } = useAIs()
  const [inside, setInside] = useState<{ id: string; part: 'model' | 'steps' }>()
  const leave = () => setInside(undefined)
  if (!ais) return <Turn>{children}</Turn>

  const { use, always, programs } = ais
  const opened = programs.find(({ id }) => id === inside?.id)
  if (opened && inside!.part === 'steps') {
    return <Steps key="steps" program={opened} looking={looking} onLook={look} onBack={leave} />
  }
  if (opened) {
    const { id, askModel } = opened
    const pick = ([value]: string[]) => {
      const { label } = askModel!.options!.find(option => option.value === value)!
      choose(id, always, { id: value!, name: nameIn(label), usual: false })
      leave()
    }
    return (
      <Question
        key="model"
        field={askModel!}
        find={findIn(askModel!.options!)}
        perPage={modelsPerPage}
        onAnswer={pick}
        onBack={leave}
      />
    )
  }
  const open = (program: AIProgram) => {
    if (program.state === 'signed_out') setInside({ id: program.id, part: 'steps' })
    else if (program.id !== use) choose(program.id, always)
  }
  const here = programs.filter(({ state }) => state !== 'missing')
  const more = programs.filter(({ state }) => state === 'missing')
  return (
    <Turn key="programs" ends={ends?.(use)}>
      {children}
      <section className="group programs">
        <h4>On this computer</h4>
        <ul className="list glides">
          <Glide />
          {here.map(program => (
            <li key={program.id}>
              <button type="button" className="face" aria-pressed={program.id === use} onClick={() => open(program)}>
                <Tick on={program.id === use} />
                <b>{program.name}</b>
                <span>{looking && program.state === 'untold' ? 'Looking…' : program.says}</span>
                {program.state === 'signed_out' && <Icon name="next" />}
              </button>
              <AnimatePresence initial={false}>
                {program.id === use && (
                  <Settings
                    program={program}
                    always={always}
                    onModel={() => setInside({ id: program.id, part: 'model' })}
                    onAlways={always => choose(program.id, always)}
                  />
                )}
              </AnimatePresence>
            </li>
          ))}
          {!needed && (
            <li>
              <button type="button" className="face" aria-pressed={!use} onClick={() => use && choose('', false)}>
                <Tick on={!use} />
                <b>No AI, only quick checks</b>
              </button>
            </li>
          )}
        </ul>
        {needed && !here.length && <p className="soft">None yet. You can add one of these.</p>}
      </section>
      {more.length > 0 && (
        <section className="group programs">
          <h4>More that you can add</h4>
          <ul className="list glides">
            <Glide />
            {more.map(({ id, name, needs }) => (
              <li key={id}>
                <button type="button" className="face" onClick={() => setInside({ id, part: 'steps' })}>
                  <span className="words told">
                    <b>{name}</b>
                    <span>Needs: {needs}</span>
                  </span>
                  <span>Set up</span>
                  <Icon name="next" />
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </Turn>
  )
}
