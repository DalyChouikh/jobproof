import { animate, useReducedMotion } from 'motion/react'
import { useCallback, useMemo, useState, type RefObject } from 'react'
import type { Job } from '../api'
import { calm } from '../ui/parts'

export function quotesOf(job: Job): string[] {
  const all = job.ad.flatMap(line => line.runs.flatMap(run => run.proves ?? []))
  return [...new Set(all)]
}

export function aboutQuote(job: Job, quote: string): string {
  const names = [
    ...job.rows.filter(row => row.quote === quote).map(row => row.check),
    ...job.goodToKnow.filter(extra => extra.quote === quote).map(extra => extra.about),
  ]
  if (job.pay?.quote === quote) names.push(job.pay.check)
  return [...new Set(names)].join(', ')
}

export interface Proofs {
  quotes: string[]
  shown: string | null
  show: (quote: string) => void
  clear: () => void
}

export function useProofs(job: Job | undefined, scroller: RefObject<HTMLElement | null>): Proofs {
  const still = useReducedMotion()
  const [shown, setShown] = useState<string | null>(null)
  const quotes = useMemo(() => (job ? quotesOf(job) : []), [job])

  const show = useCallback(
    (quote: string) => {
      setShown(quote)
      const box = scroller.current
      const mark = box?.querySelector(`[data-starts~="${quotes.indexOf(quote)}"]`)
      if (!box || !mark) return
      const offset = mark.getBoundingClientRect().top - box.getBoundingClientRect().top
      const top = Math.max(0, offset + box.scrollTop - box.clientHeight * 0.4)
      if (still) return box.scrollTo(0, top)
      const run = animate(box.scrollTop, top, {
        ...calm,
        visualDuration: 0.5,
        onUpdate: value => (box.scrollTop = value),
      })
      for (const type of ['wheel', 'touchstart']) {
        box.addEventListener(type, () => run.stop(), { once: true, passive: true })
      }
    },
    [quotes, scroller, still],
  )
  const clear = useCallback(() => setShown(null), [])
  return { quotes, shown, show, clear }
}
