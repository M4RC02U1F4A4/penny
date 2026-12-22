import { describe, expect, it } from 'vitest'
import { axisK } from '../../components/charts/ticks'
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

describe('axisK', () => {
  it('writes thousands of euro with the decimal comma and the true minus', () => {
    expect(axisK(0)).toBe('0')
    expect(axisK(50000)).toBe('0,5k')
    expect(axisK(-125000)).toBe('−1,25k')
    expect(axisK(150000000)).toBe('1.500k')
  })
})
