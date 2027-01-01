const reach = 128
const away = -1e4
const lit = '.glass, .button, .lead'
const moving = '.glides :is(button, a, label, [role="option"]):not(:disabled, .button)'

interface Point {
  x: number
  y: number
}

const between = (value: number) => Math.max(-1, Math.min(1, value))

const distance = (at: Point, box: DOMRect) =>
  Math.hypot(Math.max(box.left - at.x, 0, at.x - box.right), Math.max(box.top - at.y, 0, at.y - box.bottom))

const within = (at: Point, box: DOMRect) => ({ x: `${at.x - box.left}px`, y: `${at.y - box.top}px` })

function write(element: HTMLElement, values: Record<string, string>): void {
  for (const [name, value] of Object.entries(values)) element.style.setProperty(`--${name}`, value)
}

/**
 * Glass catches light near the pointer, buttons lean towards it, and one highlight slides from row to row.
 * One listener and one frame serve the whole page, and each frame measures everything before it writes.
 */
export function followPointer(root: HTMLElement): () => void {
  const at = { x: away, y: away }
  let over: Element | null = null
  let frame = 0
  let glowing = new Map<HTMLElement, Record<string, string>>()
  let lifted: HTMLElement | null = null
  let glide: HTMLElement | null = null
  const resized = new ResizeObserver(lookAgain)

  function shine(): () => void {
    const next = new Map<HTMLElement, Record<string, string>>()
    for (const element of root.querySelectorAll<HTMLElement>(lit)) {
      const box = element.getBoundingClientRect()
      const light = 1 - distance(at, box) / reach
      if (box.width && light > 0) next.set(element, { ...within(at, box), light: light.toFixed(2) })
    }
    return () => {
      for (const element of glowing.keys()) if (!next.has(element)) write(element, { light: '0' })
      next.forEach((values, element) => write(element, values))
      glowing = next
    }
  }

  function lift(): () => void {
    const next = over?.closest<HTMLElement>('.lifts:not(:disabled)') ?? null
    const box = next?.getBoundingClientRect()
    const before = lifted
    lifted = next
    return () => {
      if (before && before !== next) write(before, { leanx: '0', leany: '0' })
      if (!next || !box) return
      write(next, {
        leanx: between(((at.x - box.left) / box.width) * 2 - 1).toFixed(2),
        leany: between(((at.y - box.top) / box.height) * 2 - 1).toFixed(2),
      })
    }
  }

  function slide(): () => void {
    const item = over?.closest<HTMLElement>(moving)
    const group = item?.closest<HTMLElement>('.glides')
    const next = group?.querySelector<HTMLElement>(':scope > .glide') ?? null
    const before = glide
    glide = next
    if (next !== before) {
      resized.disconnect()
      if (group && next) resized.observe(group)
    }
    const leave = () => {
      if (before && before !== next) delete before.dataset.on
    }
    if (!item || !group || !next) return leave
    const outer = group.getBoundingClientRect()
    const box = item.getBoundingClientRect()
    const left = box.left - outer.left + group.scrollLeft
    const top = box.top - outer.top + group.scrollTop
    const { borderRadius } = getComputedStyle(item)
    return () => {
      leave()
      const forward = left + top > parseFloat(next.style.left || '0') + parseFloat(next.style.top || '0')
      next.toggleAttribute('data-still', !('on' in next.dataset))
      next.dataset.way = forward ? 'on' : 'back'
      next.dataset.on = ''
      Object.assign(next.style, {
        left: `${left}px`,
        top: `${top}px`,
        right: `${outer.width - left - box.width}px`,
        bottom: `${outer.height - top - box.height}px`,
        borderRadius,
      })
      write(next, within(at, box))
    }
  }

  function paint(): void {
    frame = 0
    for (const apply of [shine(), lift(), slide()]) apply()
  }

  function follow(event: PointerEvent): void {
    at.x = event.clientX
    at.y = event.clientY
    over = event.pointerType === 'mouse' ? (event.target as Element) : null
    frame ||= requestAnimationFrame(paint)
  }

  /** What lies under a pointer that rests can change, too. */
  function lookAgain(): void {
    over = over && document.elementFromPoint(at.x, at.y)
    frame ||= requestAnimationFrame(paint)
  }

  function leave(): void {
    at.x = at.y = away
    over = null
    frame ||= requestAnimationFrame(paint)
  }

  const lifetime = new AbortController()
  const on = (type: string, run: (event: PointerEvent) => void) =>
    root.addEventListener(type, event => run(event as PointerEvent), { passive: true, signal: lifetime.signal })
  on('pointermove', follow)
  on('pointerdown', follow)
  on('pointerleave', leave)
  on('pointercancel', leave)
  root.addEventListener('scroll', lookAgain, { capture: true, passive: true, signal: lifetime.signal })
  on('pointerup', event => event.pointerType !== 'mouse' && leave())
  return () => {
    lifetime.abort()
    resized.disconnect()
    cancelAnimationFrame(frame)
  }
}
