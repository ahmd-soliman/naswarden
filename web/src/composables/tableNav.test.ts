import { describe, expect, it } from 'vitest'
import { nextIndex } from './tableNav'

describe('nextIndex', () => {
  it('moves one step with the arrow keys of the axis', () => {
    expect(nextIndex('ArrowDown', 1, 5, 'vertical')).toBe(2)
    expect(nextIndex('ArrowUp', 1, 5, 'vertical')).toBe(0)
    expect(nextIndex('ArrowRight', 1, 5, 'horizontal')).toBe(2)
    expect(nextIndex('ArrowLeft', 1, 5, 'horizontal')).toBe(0)
  })
  it('stops at the ends instead of wrapping', () => {
    expect(nextIndex('ArrowUp', 0, 5, 'vertical')).toBe(0)
    expect(nextIndex('ArrowDown', 4, 5, 'vertical')).toBe(4)
  })
  it('jumps with Home and End', () => {
    expect(nextIndex('Home', 3, 5, 'vertical')).toBe(0)
    expect(nextIndex('End', 1, 5, 'horizontal')).toBe(4)
  })
  it('ignores other keys and the other axis', () => {
    expect(nextIndex('a', 1, 5, 'vertical')).toBeNull()
    expect(nextIndex('ArrowLeft', 1, 5, 'vertical')).toBeNull()
    expect(nextIndex('ArrowDown', 1, 5, 'horizontal')).toBeNull()
    expect(nextIndex('ArrowDown', 0, 0, 'vertical')).toBeNull()
  })
})
