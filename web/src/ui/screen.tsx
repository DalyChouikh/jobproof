import { motion } from 'motion/react'
import { useEffect, useRef, type ReactNode } from 'react'
import { useView } from '../page'
import { useFocusBack } from './focus'
import { useKeys } from './keys'
import { useTitle } from './title'

interface ScreenProps {
  title: string
  className: string
  bar: ReactNode
  children: ReactNode
  /** Another step begins at its top. */
  step?: unknown
  onClose: () => void
  /** What gets the focus when it closes. */
  returnTo: () => HTMLElement | null
}

/** A whole page over the one that opened it. */
export function Screen({ title, className, bar, children, step, onClose, returnTo }: ScreenProps) {
  const { sheet } = useView()
  const view = useRef<HTMLElement>(null)
  const scroller = useRef<HTMLDivElement>(null)
  useKeys({ Escape: !sheet && onClose })
  useEffect(() => scroller.current?.focus({ preventScroll: true }), [])
  useEffect(() => void scroller.current?.scrollTo(0, 0), [step])
  useTitle(title)
  useFocusBack(view, returnTo)
  return (
    <motion.main
      ref={view}
      className={`paper ${className}`}
      aria-label={title}
      initial={{ opacity: 0, y: 32 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, y: 32, pointerEvents: 'none', transition: { duration: 0.15 } }}
    >
      <div className="scroll" ref={scroller} tabIndex={-1}>
        <div className="fade" />
        {children}
      </div>
      <div className="bar">{bar}</div>
    </motion.main>
  )
}
