import { describe, expect, it } from 'vitest'
import { atSameDay, categoryDeltas, cumulative, highest, mondayOffset, paceLine } from './analysis'

const days = (...totals: number[]) => totals.map((total, i) => ({ date: `2026-11-${String(i + 1).padStart(2, '0')}`, total }))

describe('analysis helpers (issue #180)', () => {
  it('adds the days up, a refund lowering the line', () => {
    expect(cumulative(days(1000, 0, 2500, -500))).toEqual([1000, 1000, 3500, 3000])
    expect(cumulative([])).toEqual([])
  })
  it('draws the pace of an average as a straight line to it', () => {
    expect(paceLine(30000, 3)).toEqual([10000, 20000, 30000])
    expect(paceLine(10000, 3)).toEqual([3333, 6667, 10000])
  })
  it('reads another period at the same day, its last day when shorter', () => {
    const oct = days(100, 200, 300)
    expect(atSameDay(oct, 2)).toBe(300)
    expect(atSameDay(oct, 31)).toBe(600)
    expect(atSameDay([], 5)).toBe(0)
  })
  it('lines categories up, the biggest change first', () => {
    const now = [{ category_id: 'tech', total: 36900 }, { category_id: 'cibo', total: 23140 }, { category_id: null, total: 1240 }]
    const before = [{ category_id: 'cibo', total: 25130 }, { category_id: 'svago', total: 5960 }]
    expect(categoryDeltas(now, before)).toEqual([
      { category_id: 'tech', now: 36900, before: 0, diff: 36900 },
      { category_id: 'svago', now: 0, before: 5960, diff: -5960 },
      { category_id: 'cibo', now: 23140, before: 25130, diff: -1990 },
      { category_id: null, now: 1240, before: 0, diff: 1240 },
    ])
  })
  it('finds the highest value, none when all are zero or below', () => {
    expect(highest([0, 3, 9, 9, 1])).toBe(2)
    expect(highest([0, -2])).toBe(-1)
  })
  it('counts the blanks before the first of a month, Monday first', () => {
    expect(mondayOffset('2026-11-01')).toBe(6) // a Sunday
    expect(mondayOffset('2026-12-01')).toBe(1) // a Tuesday
    expect(mondayOffset('2026-06-01')).toBe(0) // a Monday
  })
})
