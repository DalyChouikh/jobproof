import { motion } from 'motion/react'
import type { Stage } from '../api'

/** The parts of the setup, and how far the user is in each. */
export function Stages({ stages }: { stages: Stage[] }) {
  const now = stages.findIndex(({ at, of }) => at < of)
  return (
    <ol className="stages" aria-label="Setup">
      {stages.map(({ name, at, of }, index) => (
        <li key={name} aria-current={index === now ? 'step' : undefined}>
          <i>
            <motion.i initial={false} animate={{ scaleX: at / of }} />
          </i>
          <span>
            {name}
            {index === now && of > 1 && (
              <small>
                {at + 1} of {of}
              </small>
            )}
          </span>
        </li>
      ))}
    </ol>
  )
}
