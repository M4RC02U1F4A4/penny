import { describe, expect, it } from 'vitest'
import { followToday, keepPick, periodLabel, periodRange, previousPeriod, type PeriodValue } from './period'

describe('period', () => {
  const nov: PeriodValue = { kind: 'month', value: '2026-11' }
  const dec: PeriodValue = { kind: 'month', value: '2026-12' }
  it('keeps the current month as "current", so it rolls over with today', () => {
    const chosen = keepPick(nov, nov)
    expect(chosen).toBeNull()
    expect(followToday(chosen, nov)).toEqual(nov)
    // a day later the month has changed: the page follows
    expect(followToday(chosen, dec)).toEqual(dec)
  })
  it('keeps any other pick as it is', () => {
    const oct: PeriodValue = { kind: 'month', value: '2026-10' }
    expect(followToday(keepPick(oct, nov), dec)).toEqual(oct)
    const year: PeriodValue = { kind: 'year', value: '2026' }
    expect(keepPick(year, nov)).toEqual(year)
  })
})

describe('the whole history as a period (issue #161)', () => {
  it('runs from the first account to today', () => {
    expect(periodRange({ kind: 'all', value: '' }, '2024-03-15', '2026-12-01')).toEqual({ from: '2024-03-15', to: '2026-12-01' })
  })
  it('reads "Tutto" and has nothing before it', () => {
    expect(periodLabel({ kind: 'all', value: '' })).toBe('Tutto')
    expect(previousPeriod({ kind: 'all', value: '' })).toEqual({ kind: 'all', value: '' })
  })
})
