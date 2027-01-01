import { animate, useReducedMotion } from 'motion/react'
import { useCallback, useEffect, useMemo, useState, type RefObject } from 'react'
import type { Job } from '../api'
import { calm } from '../ui/parts'

/** The bars above and below never cover more than this. */
const bars = 112

function quotesOf(job: Job): string[] {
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

/** Shows the sentence behind an answer, once the ad itself is on the screen. */
export function useProofs(job: Job | undefined, scroller: RefObject<HTMLElement | null>, onShow: () => void): Proofs {
  const still = useReducedMotion()
  const [shown, setShown] = useState<{ quote: string } | null>(null)
  const quotes = useMemo(() => (job ? quotesOf(job) : []), [job])

  useEffect(() => {
    const box = scroller.current
    const mark = shown && box?.querySelector(`[data-starts~="${quotes.indexOf(shown.quote)}"]`)
    if (!box || !mark) return
    const offset = mark.getBoundingClientRect().top - box.getBoundingClientRect().top
    if (offset >= bars && offset <= box.clientHeight - bars) return
    const top = Math.max(0, offset + box.scrollTop - box.clientHeight * 0.4)
    if (still) {
      box.scrollTo(0, top)
      return
    }
    const run = animate(box.scrollTop, top, {
      ...calm,
      visualDuration: 0.5,
      onUpdate: value => (box.scrollTop = value),
    })
    const stop = () => run.stop()
    for (const type of ['wheel', 'touchstart']) box.addEventListener(type, stop, { once: true, passive: true })
    return stop
  }, [shown, quotes, scroller, still])

  const show = useCallback(
    (quote: string) => {
      onShow()
      setShown({ quote })
    },
    [onShow],
  )
  const clear = useCallback(() => setShown(null), [])
  return { quotes, shown: shown?.quote ?? null, show, clear }
}
