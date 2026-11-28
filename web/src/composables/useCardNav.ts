import { onBeforeUnmount, onMounted } from 'vue'
import { neighbour } from './cardNav'

// Everything that opens the detail panel and is not a table row: the cards and
// the Data protection task rows.
export const CARD_SELECTOR = '.app__content .card--clickable, .app__content .prot .row'
const OPEN = '.card--open, .row--active'
const DOCKED_PANEL_OPEN = '.drawer--docked.open'

const visible = (el: Element) => el.getClientRects().length > 0

// Arrow keys move focus between cards (Home/End jump to the first/last), and
// while the docked detail panel is open the panel follows the focused card.
// A click focuses the card too, so the arrows work right after it.
export function useCardNav() {
  function onKeydown(e: KeyboardEvent) {
    if (e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
    const cur = document.activeElement
    if (!(cur instanceof HTMLElement) || !cur.matches(CARD_SELECTOR)) return
    const items = [...document.querySelectorAll<HTMLElement>(CARD_SELECTOR)].filter(visible)
    const n = neighbour(e.key, items.map((el) => el.getBoundingClientRect()), items.indexOf(cur))
    if (n === null) return
    e.preventDefault()
    const next = items[n]
    next.focus()
    // Only select when the panel is already open; re-selecting the open one would close it.
    if (document.querySelector(DOCKED_PANEL_OPEN) && !next.matches(OPEN)) next.click()
  }

  function onPointerDown(e: Event) {
    const card = e.target instanceof Element ? e.target.closest<HTMLElement>(CARD_SELECTOR) : null
    if (card && card !== document.activeElement) card.focus({ preventScroll: true })
  }

  onMounted(() => {
    document.addEventListener('keydown', onKeydown)
    document.addEventListener('mousedown', onPointerDown, true)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('keydown', onKeydown)
    document.removeEventListener('mousedown', onPointerDown, true)
  })
}
