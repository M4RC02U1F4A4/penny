import { describe, expect, it } from 'vitest'
import { byDay, lastSixMonths, splitNetWorth, sparkPoints } from './overview'

describe('lastSixMonths', () => {
  it('ends with the month of the period', () => {
    expect(lastSixMonths({ kind: 'month', value: '2026-11' }, '2026-12-02')).toEqual({ from: '2026-06-01', to: '2026-11-30' })
  })
  it('takes the last six months of a past year', () => {
    expect(lastSixMonths({ kind: 'year', value: '2025' }, '2026-12-02')).toEqual({ from: '2025-07-01', to: '2025-12-31' })
  })
  it('stops at the current month in the current year', () => {
    expect(lastSixMonths({ kind: 'year', value: '2026' }, '2026-03-10')).toEqual({ from: '2025-10-01', to: '2026-03-31' })
  })
})

describe('splitNetWorth', () => {
  it('adds up cash and investment accounts', () => {
    const accounts = [{ id: 'a', kind: 'checking' }, { id: 'b', kind: 'investment' }, { id: 'c', kind: 'cash' }]
    const values = [{ account_id: 'a', end: 2279037 }, { account_id: 'b', end: 4154728 }, { account_id: 'c', end: 111190 }]
    expect(splitNetWorth(accounts, values)).toEqual({ cash: 2390227, investments: 4154728 })
  })
  it('ignores values of unknown accounts', () => {
    expect(splitNetWorth([], [{ account_id: 'x', end: 100 }])).toEqual({ cash: 0, investments: 0 })
  })
})

describe('byDay', () => {
  it('groups consecutive items by date with their total', () => {
    const items = [{ date: '2026-12-02', a: -6258 }, { date: '2026-12-01', a: -3800 }, { date: '2026-12-01', a: 2490 }]
    expect(byDay(items, (t) => t.a).map((d) => [d.date, d.total, d.items.length])).toEqual([
      ['2026-12-02', -6258, 1],
      ['2026-12-01', -1310, 2],
    ])
  })
  it('gives nothing for no items', () => {
    expect(byDay([], () => 0)).toEqual([])
  })
})

describe('sparkPoints', () => {
  it('draws equal values as a flat line in the middle', () => {
    expect(sparkPoints([1, 1, 1], 100, 20)).toEqual([[0, 10], [50, 10], [100, 10]])
  })
  it('puts the smallest at the bottom and the largest at the top', () => {
    expect(sparkPoints([0, 10], 100, 20)).toEqual([[0, 20], [100, 0]])
  })
  it('centres a single value', () => {
    expect(sparkPoints([5], 100, 20)).toEqual([[100, 10]])
  })
  it('gives nothing for no values', () => {
    expect(sparkPoints([], 100, 20)).toEqual([])
  })
})
