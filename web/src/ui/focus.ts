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
