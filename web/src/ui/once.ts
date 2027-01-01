import { useEffect, useState } from 'react'

/** Asks when this part of the page appears, and keeps the answer. */
export function useOnce<T>(ask: () => Promise<T>): { value?: T; problem?: Error } {
  const [answer, setAnswer] = useState<{ value?: T; problem?: Error }>({})
  useEffect(() => {
    let here = true
    ask().then(
      value => here && setAnswer({ value }),
      (problem: Error) => here && setAnswer({ problem }),
    )
    return () => void (here = false)
  }, [])
  return answer
}
