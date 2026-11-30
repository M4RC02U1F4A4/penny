import { describe, expect, it } from 'vitest'
import { yTicks } from './LineChart'

describe('yTicks', () => {
  it('puts about three round steps inside the range', () => {
    expect(yTicks(3_850_000, 4_520_000)).toEqual([4_000_000, 4_250_000, 4_500_000])
    expect(yTicks(-120_000, 380_000)).toEqual([-100_000, 0, 100_000, 200_000, 300_000])
  })
})
