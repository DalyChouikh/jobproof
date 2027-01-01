import { useId, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'

/** Only Chromium lets a filter bend what is behind an element. */
export const canBend = /Chrome\//.test(navigator.userAgent)

const bezel = 14
const depth = 28

interface Size {
  width: number
  height: number
  source: string
}

const drawn = new Map<string, string>()

/** Draws how far each point of the glass moves what is behind it: nothing in the middle, and more towards the edge. */
function lensFor(width: number, height: number, corner: number): string {
  const key = [width, height, corner].join()
  const known = drawn.get(key)
  if (known) return known
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  const brush = canvas.getContext('2d')!
  const picture = brush.createImageData(width, height)
  const radius = Math.min(corner, width / 2, height / 2)
  for (let row = 0; row < height; row++) {
    for (let column = 0; column < width; column++) {
      const x = column + 0.5 - width / 2
      const y = row + 0.5 - height / 2
      const beyondX = Math.abs(x) - (width / 2 - radius)
      const beyondY = Math.abs(y) - (height / 2 - radius)
      const cornerX = Math.max(beyondX, 0)
      const cornerY = Math.max(beyondY, 0)
      const length = Math.hypot(cornerX, cornerY)
      const inside = radius - length - Math.min(Math.max(beyondX, beyondY), 0)
      const near = Math.max(0, 1 - Math.max(0, inside) / bezel)
      const bend = 1 - Math.sqrt(1 - near * near)
      const normalX = length > 0 ? cornerX / length : Number(beyondX > beyondY)
      const normalY = length > 0 ? cornerY / length : Number(beyondX <= beyondY)
      picture.data.set(
        [128 - Math.sign(x) * normalX * bend * 127, 128 - Math.sign(y) * normalY * bend * 127, 128, 255],
        (row * width + column) * 4,
      )
    }
  }
  brush.putImageData(picture, 0, 0)
  const source = canvas.toDataURL()
  drawn.set(key, source)
  return source
}

export function useLens<E extends HTMLElement>(
  on: boolean,
  blur: number,
): [ref: RefObject<E | null>, style: CSSProperties | undefined, filter: ReactNode] {
  const ref = useRef<E>(null)
  const id = `lens${useId().replace(/[^a-z0-9]/gi, '')}`
  const [lens, setLens] = useState<Size>()

  useLayoutEffect(() => {
    const element = ref.current
    if (!element || !on || !canBend) return setLens(undefined)
    const measure = () => {
      const width = Math.round(element.offsetWidth)
      const height = Math.round(element.offsetHeight)
      const corner = parseFloat(getComputedStyle(element).borderTopLeftRadius) || 0
      if (width >= 8 && height >= 8) setLens({ width, height, source: lensFor(width, height, corner) })
    }
    measure()
    const watcher = new ResizeObserver(measure)
    watcher.observe(element)
    return () => watcher.disconnect()
  }, [on])

  if (!lens) return [ref, undefined, null]
  const { width, height, source } = lens
  const filter = (
    <svg className="lens" aria-hidden="true">
      <filter
        id={id}
        filterUnits="userSpaceOnUse"
        x="0"
        y="0"
        width={width}
        height={height}
        colorInterpolationFilters="sRGB"
      >
        <feImage href={source} x="0" y="0" width={width} height={height} result="lens" preserveAspectRatio="none" />
        <feDisplacementMap in="SourceGraphic" in2="lens" scale={depth * 2} xChannelSelector="R" yChannelSelector="G" />
      </filter>
    </svg>
  )
  return [ref, { backdropFilter: `url(#${id}) blur(${blur}px) saturate(1.5)` }, filter]
}
