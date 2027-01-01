import { motion } from 'motion/react'
import { useId } from 'react'
import { Icon, type IconName } from './icon'
import { Glass, Glide, quick } from './parts'

export interface Tab<V extends string> {
  value: V
  label: string
  icon?: IconName
  count?: number
}

interface TabsProps<V extends string> {
  name: string
  tabs: Tab<V>[]
  current: V
  onChoose: (value: V) => void
  /** In the bar on top, and not at the bottom of a narrow window. */
  inline?: boolean
}

export function Tabs<V extends string>({ name, tabs, current, onChoose, inline }: TabsProps<V>) {
  const id = useId()
  return (
    <nav aria-label={name}>
      <Glass className={inline ? 'tabs inline glides' : 'tabs glides'}>
        <Glide />
        {tabs.map(({ value, label, icon, count }) => (
          <button
            type="button"
            key={value}
            aria-current={value === current ? 'page' : undefined}
            onClick={() => onChoose(value)}
          >
            {value === current && <motion.i layoutId={id} transition={quick} />}
            {icon && <Icon name={icon} size={24} />}
            <span>{label}</span>
            {!!count && <small>{count}</small>}
          </button>
        ))}
      </Glass>
    </nav>
  )
}
