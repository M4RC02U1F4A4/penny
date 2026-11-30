import { describe, expect, it } from 'vitest'
import type { CategoryRow, MonthSummary, Summary } from '../../api/types'
import { monthStarts } from './CategoryTab'
import { shownMonths } from './MonthlyTab'

const row = (buckets: [string, number][]): CategoryRow => ({
  category_id: 'spesa', parent_id: null, net: buckets.reduce((s, [, n]) => s + n, 0), own: 0, out: 0, in: 0,
  buckets: buckets.map(([start, net]) => ({ start, net })),
})

describe('report columns', () => {
  const year = { from: '2026-01-01', to: '2026-12-31' }
  it('stop at today when nothing is dated later', () => {
    const starts = monthStarts(year, [row([['2026-11-01', -500], ['2026-12-01', 0]])], '2026-11-30')
    expect(starts.at(-1)).toBe('2026-11-01')
    expect(starts).toHaveLength(11)
  })
  it('include a later month with movements, so they add up to the total', () => {
    const starts = monthStarts(year, [row([['2026-11-01', -500], ['2026-12-01', -1000]])], '2026-11-30')
    expect(starts.at(-1)).toBe('2026-12-01')
  })
  it('do the same for the monthly summary', () => {
    const zero: Summary = { income: 0, expenses: 0, invested: 0, investment_fees: 0, put_aside: 0, left_over: 0, put_aside_bp: null, left_over_bp: null }
    const months: MonthSummary[] = [
      { start: '2026-11-01', summary: zero },
      { start: '2026-12-01', summary: zero },
    ]
    expect(shownMonths(months, '2026-11-30').map((m) => m.start)).toEqual(['2026-11-01'])
    months[1] = { start: '2026-12-01', summary: { ...zero, expenses: 2500 } }
    expect(shownMonths(months, '2026-11-30').map((m) => m.start)).toEqual(['2026-11-01', '2026-12-01'])
  })
})
