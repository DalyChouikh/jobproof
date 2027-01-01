import { useIsPresent } from 'motion/react'
import { useEffect, useEffectEvent, type RefObject } from 'react'

/**
 * Moves the focus into a new part of the page: to its text field, else to the part itself.
 * A button never takes it, because an Enter key that is still down would press it.
 */
export function enterPart(part: HTMLElement): void {
  const field = part.querySelector<HTMLElement>('textarea, input:not([type="checkbox"], [type="radio"])')
  if (!field) part.tabIndex = -1
  const place = field ?? part
  place.focus({ preventScroll: true })
}

/** Gives the focus back as soon as a part closes, and not after it faded, when the user may type elsewhere. */
export function useFocusBack(part: RefObject<HTMLElement | null>, to: () => HTMLElement | null | undefined): void {
  const open = useIsPresent()
  const giveBack = useEffectEvent(() => {
    const now = document.activeElement
    if (now === document.body || part.current?.contains(now)) to()?.focus({ preventScroll: true })
  })
  useEffect(() => {
    if (!open) giveBack()
  }, [open])
}
