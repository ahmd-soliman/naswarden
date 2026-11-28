import { describe, expect, it } from 'vitest'
import { neighbour, type Box } from './cardNav'

// 3 columns x 2 rows of 100x80 cards, plus one card alone on a third row.
//   0 1 2
//   3 4 5
//   6
const box = (col: number, row: number): Box => ({ left: col * 110, right: col * 110 + 100, top: row * 90, bottom: row * 90 + 80 })
const grid = [box(0, 0), box(1, 0), box(2, 0), box(0, 1), box(1, 1), box(2, 1), box(0, 2)]

describe('neighbour', () => {
  it('Left and Right step through DOM order and stop at the ends', () => {
    expect(neighbour('ArrowRight', grid, 1)).toBe(2)
    expect(neighbour('ArrowLeft', grid, 1)).toBe(0)
    expect(neighbour('ArrowRight', grid, 2)).toBe(3) // wraps onto the next row
    expect(neighbour('ArrowLeft', grid, 0)).toBeNull()
    expect(neighbour('ArrowRight', grid, 6)).toBeNull()
  })
  it('Down and Up keep the column', () => {
    expect(neighbour('ArrowDown', grid, 1)).toBe(4)
    expect(neighbour('ArrowUp', grid, 4)).toBe(1)
    expect(neighbour('ArrowDown', grid, 3)).toBe(6)
  })
  it('Down onto a shorter row picks the closest card', () => {
    expect(neighbour('ArrowDown', grid, 5)).toBe(6)
    expect(neighbour('ArrowUp', grid, 6)).toBe(3)
  })
  it('does not move past the first or last row', () => {
    expect(neighbour('ArrowUp', grid, 1)).toBeNull()
    expect(neighbour('ArrowDown', grid, 6)).toBeNull()
  })
  it('Home and End jump to the first and last card', () => {
    expect(neighbour('Home', grid, 4)).toBe(0)
    expect(neighbour('End', grid, 4)).toBe(6)
    expect(neighbour('Home', grid, 0)).toBeNull()
  })
  it('tolerates cards of slightly different height in a row', () => {
    const uneven = [box(0, 0), { ...box(1, 0), top: 8, bottom: 90 }, box(0, 1), box(1, 1)]
    expect(neighbour('ArrowDown', uneven, 1)).toBe(3)
  })
  it('ignores other keys', () => {
    expect(neighbour('a', grid, 1)).toBeNull()
  })
})
