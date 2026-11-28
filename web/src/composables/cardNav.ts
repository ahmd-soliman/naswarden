// Spatial arrow-key navigation across a grid of cards. Boxes are the cards'
// bounding rectangles in DOM order.
export interface Box {
  left: number
  top: number
  right: number
  bottom: number
}

// Cards of one grid row can differ a little in height; tops within this many
// pixels count as the same row.
const ROW_TOLERANCE = 24

const cx = (b: Box) => (b.left + b.right) / 2
const cy = (b: Box) => (b.top + b.bottom) / 2

/**
 * Index of the card to focus after `key` from card `i`, or null when the key
 * does not move anywhere (not a navigation key, or already at the edge).
 * Left/Right step through DOM order; Up/Down go to the nearest row above or
 * below and pick the card whose centre is closest horizontally.
 */
export function neighbour(key: string, boxes: Box[], i: number): number | null {
  const n = boxes.length
  if (i < 0 || i >= n) return null
  if (key === 'Home') return i === 0 ? null : 0
  if (key === 'End') return i === n - 1 ? null : n - 1
  if (key === 'ArrowLeft') return i > 0 ? i - 1 : null
  if (key === 'ArrowRight') return i < n - 1 ? i + 1 : null
  if (key !== 'ArrowUp' && key !== 'ArrowDown') return null

  const cur = boxes[i]
  const down = key === 'ArrowDown'
  const candidates: number[] = []
  boxes.forEach((b, j) => {
    if (j === i) return
    if (down ? b.top >= cy(cur) && b.top > cur.top : b.bottom <= cy(cur) && b.top < cur.top) candidates.push(j)
  })
  if (candidates.length === 0) return null
  const rowTop = down ? Math.min(...candidates.map((j) => boxes[j].top)) : Math.max(...candidates.map((j) => boxes[j].top))
  const row = candidates.filter((j) => Math.abs(boxes[j].top - rowTop) <= ROW_TOLERANCE)
  return row.reduce((best, j) => (Math.abs(cx(boxes[j]) - cx(cur)) < Math.abs(cx(boxes[best]) - cx(cur)) ? j : best))
}
