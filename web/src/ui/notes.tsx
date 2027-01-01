import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useState } from 'react'
import { useActions, useView } from '../page'
import { isInside, useRoute } from '../route'
import { Action } from './parts'

const readingTime = 7000

/** An offer waits while the user fills something in, where it would cover the next button. */
export function Notes() {
  const { note: next } = useView()
  const { say } = useActions()
  const route = useRoute()
  const fillsIn = isInside(route) || !!route.setup
  const note = next?.stays && fillsIn ? null : next
  const [held, hold] = useState(false)
  useEffect(() => {
    if (!note || note.stays || held) return
    const timer = setTimeout(() => say(null), readingTime)
    return () => clearTimeout(timer)
  }, [note, held, say])

  const take = (act: () => void) => {
    say(null)
    act()
  }
  return (
    <div className="notes" role="status" onPointerEnter={() => hold(true)} onPointerLeave={() => hold(false)}>
      <AnimatePresence mode="wait">
        {note && (
          <motion.div
            key={note.text}
            className="glass large note"
            initial={{ opacity: 0, y: 24 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: 24, transition: { duration: 0.12 } }}
          >
            <span>{note.text}</span>
            <div className="tools">
              {note.actions?.map(({ label, act }) => (
                <Action key={label} onClick={() => take(act)}>
                  {label}
                </Action>
              ))}
              {(note.stays || !note.actions) && <Action flat icon="close" label="Close" onClick={() => say(null)} />}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
