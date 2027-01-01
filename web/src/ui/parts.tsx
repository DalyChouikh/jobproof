import { motion, type HTMLMotionProps } from 'motion/react'
import { createContext, useContext, useId, useSyncExternalStore, type KeyboardEvent, type ReactNode } from 'react'
import { Icon, type IconName } from './icon'
import { takeKey } from './keys'
import { useLens } from './lens'

export const calm = { type: 'spring', visualDuration: 0.35, bounce: 0 } as const
export const quick = { type: 'spring', visualDuration: 0.28, bounce: 0.12 } as const

const corner = 24
const floatingCorner = 32

const narrowScreen = matchMedia('(max-width: 743px)')
const fingers = matchMedia('(pointer: coarse)')
const night = matchMedia('(prefers-color-scheme: dark)')

function useMedia(media: MediaQueryList): boolean {
  return useSyncExternalStore(
    tell => {
      media.addEventListener('change', tell)
      return () => media.removeEventListener('change', tell)
    },
    () => media.matches,
  )
}

export const useNarrow = () => useMedia(narrowScreen)
export const useTouch = () => useMedia(fingers)
export const useNight = () => useMedia(night)

export const Bending = createContext(false)

interface GlassStyle {
  /** Large pieces hold more text, so what is behind them is blurred more and isn't bent. */
  large?: boolean
}

export function Glass({ large, className = '', children, style, ...rest }: HTMLMotionProps<'div'> & GlassStyle) {
  const [ref, lens, filter] = useLens<HTMLDivElement>(useContext(Bending) && !large, 3)
  return (
    <>
      <motion.div
        ref={ref}
        className={`glass ${large ? 'large ' : ''}${className}`}
        style={{ ...style, ...lens }}
        {...rest}
      >
        {children}
      </motion.div>
      {filter}
    </>
  )
}

interface ButtonStyle {
  icon?: IconName
  children?: ReactNode
  label?: string
  primary?: boolean
  /** It lies in a bar that is glass already. */
  flat?: boolean
  floats?: boolean
}

type ButtonProps = Omit<HTMLMotionProps<'button'>, 'children'> & ButtonStyle

function buttonParts(
  { icon, children, label, primary, flat, floats, className = '', ...rest }: ButtonProps,
  kind: string,
) {
  const words = children === undefined ? 'round' : ''
  const names = [kind, floats ? 'floats' : words, primary && 'primary', !flat && 'lifts', className]
  return {
    props: { type: 'button' as const, 'aria-label': label, className: names.filter(Boolean).join(' '), ...rest },
    content: (
      <>
        {icon && <Icon name={icon} size={floats || (words && !flat) ? 24 : 20} />}
        {children}
      </>
    ),
  }
}

export function Action(all: ButtonProps) {
  const { props, content } = buttonParts(all, all.flat ? 'bare' : 'button')
  return (
    <motion.button whileTap={{ scale: 0.97 }} {...props} style={{ borderRadius: corner, ...props.style }}>
      {content}
    </motion.button>
  )
}

export function GlassAction(all: ButtonProps) {
  const { props, content } = buttonParts(all, 'glass pill')
  const [ref, lens, filter] = useLens<HTMLButtonElement>(useContext(Bending), 3)
  return (
    <>
      <motion.button
        ref={ref}
        whileTap={{ scale: 0.95 }}
        {...props}
        style={{ borderRadius: all.floats ? floatingCorner : corner, ...props.style, ...lens }}
      >
        {content}
      </motion.button>
      {filter}
    </>
  )
}

export const Glide = () => <i className="glide" role="presentation" />

interface SwitchProps {
  on: boolean
  label: string
  onChange: (on: boolean) => void
}

export const Switch = ({ on, label, onChange }: SwitchProps) => (
  <button type="button" role="switch" aria-checked={on} aria-label={label} onClick={() => onChange(!on)}>
    <i />
  </button>
)

export const Tick = ({ on }: { on: boolean }) => (
  <span className="tick" data-on={on || undefined}>
    {on && <Icon name="check" size={16} />}
  </span>
)

interface Choice<V extends string> {
  value: V
  label: ReactNode
  off?: boolean
}

export function Segments<V extends string>(props: {
  name: string
  choices: Choice<V>[]
  value: V
  onPick: (value: V) => void
}) {
  const id = useId()
  const move = (event: KeyboardEvent<HTMLElement>, step: number) => {
    const free = props.choices.filter(({ off }) => !off)
    const next = free[free.findIndex(({ value }) => value === props.value) + step]
    if (!next) return
    props.onPick(next.value)
    event.currentTarget.querySelectorAll('button')[props.choices.indexOf(next)]!.focus()
  }
  return (
    <div
      className="segments glides"
      role="radiogroup"
      aria-label={props.name}
      onKeyDown={event => takeKey(event, { ArrowLeft: () => move(event, -1), ArrowRight: () => move(event, 1) })}
    >
      <Glide />
      {props.choices.map(({ value, label, off }) => (
        <button
          type="button"
          key={value}
          role="radio"
          aria-checked={props.value === value}
          disabled={off}
          onClick={() => props.onPick(value)}
        >
          {props.value === value && <motion.i layoutId={id} transition={quick} />}
          <span>{label}</span>
        </button>
      ))}
    </div>
  )
}
