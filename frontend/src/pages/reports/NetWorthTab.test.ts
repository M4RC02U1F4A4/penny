import { describe, expect, it } from 'vitest'
import { axisTicks } from './NetWorthTab'

describe('axisTicks', () => {
  it('keeps a handful of ticks when net worth is never positive', () => {
    const { step, min, max } = axisTicks(-150000, 1)
    expect((max - min) / step).toBeLessThanOrEqual(6)
    expect(min).toBeLessThanOrEqual(-150000)
    expect(max).toBeGreaterThanOrEqual(1)
  })
  it('covers a positive range', () => {
    const { step, min, max } = axisTicks(0, 4424399)
    expect(min).toBe(0)
    expect(max).toBeGreaterThanOrEqual(4424399)
    expect((max - min) / step).toBeLessThanOrEqual(6)
  })
})
