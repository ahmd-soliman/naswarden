// Arrow-key navigation for a list of focusable items (table rows, header
// buttons). Returns the index to focus next, or null when the key is not a
// navigation key. Moves stop at the ends instead of wrapping.
export function nextIndex(key: string, index: number, count: number, axis: 'vertical' | 'horizontal'): number | null {
  if (count <= 0) return null
  const [prev, next] = axis === 'vertical' ? ['ArrowUp', 'ArrowDown'] : ['ArrowLeft', 'ArrowRight']
  const last = count - 1
  if (key === prev) return Math.max(0, index - 1)
  if (key === next) return Math.min(last, index + 1)
  if (key === 'Home') return 0
  if (key === 'End') return last
  return null
}
