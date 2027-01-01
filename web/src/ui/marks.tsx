import type { Level } from '../api'

const strokes: Record<Level | 'dot', string> = {
  can_apply: 'M4 13.4c1.9 1 3.2 2.9 4.2 5.4C10.3 12.7 14.2 7.3 20.6 3.5',
  ask_first: 'M7.3 8.3C7.5 5.1 10.2 3.2 12.9 3.5c3 .4 4.6 2.9 3.5 5.4-1.1 2.4-4.1 3-4.5 6.5M11.7 20.1l.3.1',
  cant_apply: 'M2.8 16.5C6.2 8.2 9.6 5.6 8.9 10.4s-.1 7.3 3.5 1.5 4.7-6.5 3.9-1.8.5 6.2 5-2.2',
  dot: 'M11.8 12l.4.1',
}

export function Mark({ of, big = false }: { of: Level | 'dot'; big?: boolean }) {
  const size = big ? 48 : 24
  return (
    <svg
      className={big ? 'mark big' : 'mark'}
      data-of={of}
      width={size}
      height={size}
      viewBox="0 0 24 24"
      aria-hidden="true"
    >
      <path pathLength="1" d={strokes[of]} />
    </svg>
  )
}

export const verdicts: Record<Level, { short: string; long: string }> = {
  can_apply: { short: 'Can apply', long: 'You can apply' },
  ask_first: { short: 'Ask first', long: 'Ask them first' },
  cant_apply: { short: 'Can’t apply', long: 'You can’t apply' },
}
