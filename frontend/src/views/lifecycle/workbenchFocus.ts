// Keep keyboard navigation inside one teleported surface. Nested TDesign
// overlays live outside this element and retain their own Escape handlers.
export function containTabFocus(root: HTMLElement, preferred?: HTMLElement | null) {
  const stops = () => Array.from(root.querySelectorAll<HTMLElement>(
    'button, input, select, textarea, a[href], [tabindex], [contenteditable="true"]',
  )).filter(el => el.tabIndex >= 0 && !el.matches(':disabled') &&
    !el.closest('[inert], [aria-hidden="true"]') && el.getClientRects().length &&
    getComputedStyle(el).visibility !== 'hidden')

  function onKeydown(event: KeyboardEvent) {
    if (event.key !== 'Tab' || event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return
    const items = stops()
    const index = items.indexOf(document.activeElement as HTMLElement)
    if (index >= 0 && (event.shiftKey ? index > 0 : index < items.length - 1)) return
    event.preventDefault()
    const next = items[event.shiftKey ? items.length - 1 : 0]
    next?.focus()
  }
  root.addEventListener('keydown', onKeydown)
  // TDesign flips the open class before its visibility transition makes
  // controls focusable. Only wait while this particular panel is mounted.
  let frame = 0
  function enter() {
    if (!root.isConnected || root.contains(document.activeElement)) return
    if (preferred && getComputedStyle(preferred).visibility === 'hidden') {
      frame = requestAnimationFrame(enter)
      return
    }
    const target = preferred && !preferred.matches(':disabled') ? preferred : stops()[0]
    target?.focus({ preventScroll: true })
  }
  frame = requestAnimationFrame(enter)
  return () => {
    cancelAnimationFrame(frame)
    root.removeEventListener('keydown', onKeydown)
  }
}
