const slowFrame = 28
const enough = 90
const pause = 200

export function watchPace(slow: () => void): () => void {
  let last = 0
  let scrolled = 0
  let frames = 0
  let late = 0
  let frame = 0

  const count = (now: number) => {
    if (now - scrolled > pause) {
      frame = last = 0
      return
    }
    if (last) {
      frames++
      if (now - last > slowFrame) late++
    }
    last = now
    if (frames < enough) frame = requestAnimationFrame(count)
    else {
      stop()
      if (late * 3 > frames) slow()
    }
  }
  const scroll = () => {
    scrolled = performance.now()
    frame ||= requestAnimationFrame(count)
  }
  const stop = () => {
    removeEventListener('scroll', scroll, true)
    cancelAnimationFrame(frame)
  }
  addEventListener('scroll', scroll, { capture: true, passive: true })
  return stop
}
