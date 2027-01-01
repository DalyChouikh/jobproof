import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useState } from 'react'
import { useActions, useView } from '../page'
import { Action } from './parts'

const readingTime = 7000

export function Notes() {
  const { note } = useView()
  const { say } = useActions()
  const [held, hold] = useState(false)
  useEffect(() => {
    if (!note || held) return
    const timer = setTimeout(() => say(null), readingTime)
    return () => clearTimeout(timer)
  }, [note, held, say])

  const undo = () => {
    note?.undo?.()
    say(null)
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
            {note.undo ? (
              <Action onClick={undo}>Undo</Action>
            ) : (
              <Action flat icon="close" label="Close" onClick={() => say(null)} />
            )}
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
