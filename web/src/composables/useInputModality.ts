import { onBeforeUnmount, onMounted } from 'vue'

// Records whether the last input was the mouse or the keyboard on <html
// data-input>. Focus that we move from script on a click (cards, table rows)
// would otherwise show the keyboard focus ring; style.css hides the ring while
// the last input was the mouse, and the next key press brings it back.
export function useInputModality() {
  const set = (v: 'mouse' | 'keyboard') => () => {
    document.documentElement.dataset.input = v
  }
  const mouse = set('mouse')
  const keyboard = (e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return
    set('keyboard')()
  }
  onMounted(() => {
    document.addEventListener('mousedown', mouse, true)
    document.addEventListener('keydown', keyboard, true)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('mousedown', mouse, true)
    document.removeEventListener('keydown', keyboard, true)
  })
}
