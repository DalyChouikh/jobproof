import { AnimatePresence, motion, type PanInfo } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import { useActions, useView, type OpenSheet } from '../page'
import { enterPart, useFocusBack } from './focus'
import { quick, useNarrow } from './parts'

const edge = 12
const gap = 8
const roomy = 480
const topBar = 64
const farEnough = 96
const fastEnough = 600

const here = { opacity: 1, pointerEvents: 'auto' } as const
const gone = { opacity: 0, pointerEvents: 'none' } as const

/** Next to the button that opened it, or over it when the button itself turns into the sheet. */
function placeBeside(button: DOMRect | undefined, over: boolean) {
  if (!button) return { top: topBar + gap, right: 0, left: 0, marginInline: 'auto' }
  const onTheRight = button.left + button.width / 2 > innerWidth / 2
  const below = over ? button.top : button.bottom + gap
  const above = over ? button.bottom : button.top - gap
  const [roomBelow, roomAbove] = [innerHeight - below - edge, above - edge]
  const upright =
    roomBelow >= roomy
      ? { top: below, maxHeight: roomBelow }
      : roomAbove >= roomy
        ? { bottom: innerHeight - above, maxHeight: roomAbove }
        : { bottom: edge, maxHeight: innerHeight - 2 * edge }
  return onTheRight
    ? { ...upright, right: Math.max(edge, innerWidth - button.right) }
    : { ...upright, left: Math.max(edge, button.left) }
}

function Sheet({ title, body, from, shared }: OpenSheet) {
  const { closeSheet } = useActions()
  const narrow = useNarrow()
  const box = useRef<HTMLDivElement>(null)
  const [place] = useState(() => (narrow ? {} : placeBeside(from, !!shared)))

  const [before] = useState(() => document.activeElement as HTMLElement)
  useEffect(() => enterPart(box.current!), [])
  useFocusBack(box, () => before)

  const release = (_: unknown, { offset, velocity }: PanInfo) => {
    if (offset.y > farEnough || velocity.y > fastEnough) closeSheet()
  }
  return (
    <>
      <motion.div
        className="dimmed"
        initial={gone}
        animate={here}
        exit={{ ...gone, transition: { duration: 0.15 } }}
        onClick={closeSheet}
      />
      <motion.div
        ref={box}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="glass large sheet"
        style={{ borderRadius: narrow ? 32 : 24, ...place }}
        transition={quick}
        layoutId={shared}
        initial={shared ? here : narrow ? { y: '100%' } : { opacity: 0, scale: 0.96 }}
        animate={{ ...here, y: 0, scale: 1 }}
        exit={{ ...gone, transition: { duration: 0.12 } }}
        drag={narrow ? 'y' : false}
        dragConstraints={{ top: 0, bottom: 0 }}
        dragElastic={{ top: 0, bottom: 0.6 }}
        onDragEnd={release}
      >
        <motion.div className="inside" initial={{ opacity: 0 }} animate={{ opacity: 1, transition: { delay: 0.05 } }}>
          {narrow && <i className="grip" />}
          <h3>{title}</h3>
          {body}
        </motion.div>
      </motion.div>
    </>
  )
}

export function Sheets() {
  const { sheet } = useView()
  return <AnimatePresence>{sheet && <Sheet key={sheet.title} {...sheet} />}</AnimatePresence>
}
