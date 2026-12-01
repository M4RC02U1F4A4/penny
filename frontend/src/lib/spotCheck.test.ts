import { describe, expect, it } from 'vitest'
import { checkRows, checkSummary, lastMonth } from './spotCheck'

const tx = (id: string, date: string, amount: number, extra: Record<string, unknown> = {}) => ({ id, date, amount, split_id: null, split: null, ...extra })

describe('spot check of an account (issue #157)', () => {
  const items = [
    tx('a', '2026-11-29', -2140),
    tx('p2', '2026-11-28', -1800, { split_id: 's', split: { amount: -8640 } }),
    tx('p1', '2026-11-28', -6240, { split_id: 's', split: { amount: -8640 } }),
    tx('b', '2026-11-27', 286000),
    tx('fee', '2026-11-27', -295),
  ]
  it('makes a split one row with the whole payment, and keeps the others', () => {
    const rows = checkRows(items)
    expect(rows.map((r) => [r.key, r.amount])).toEqual([['a', -2140], ['split:s', -8640], ['b', 286000], ['fee', -295]])
  })
  it('counts and sums what is ticked and what is left', () => {
    const rows = checkRows(items)
    expect(checkSummary(rows, new Set(['a', 'b']))).toEqual({ ticked: { count: 2, total: 283860 }, left: { count: 2, total: -8935 } })
    expect(checkSummary(rows, new Set())).toEqual({ ticked: { count: 0, total: 0 }, left: { count: 4, total: 274925 } })
  })
  it('starts on the month before today', () => {
    expect(lastMonth('2026-12-01')).toEqual({ from: '2026-11-01', to: '2026-11-30' })
    expect(lastMonth('2026-01-15')).toEqual({ from: '2025-12-01', to: '2025-12-31' })
  })
})

describe('a spot check leaves drafts out (issue #166)', () => {
  it('has no row for a draft: it is not on the statement', () => {
    const rows = checkRows([tx('a', '2026-11-29', -2140), tx('d', '2026-11-29', -3800, { draft: true })])
    expect(rows.map((r) => r.key)).toEqual(['a'])
  })
})
