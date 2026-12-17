import { describe, expect, it } from 'vitest'
import type { YearReview } from '../../api/types'
import { changeBP, monthBars, topCategories, yearCSV } from './year'

const summary = (put_aside: number) => ({
  income: 286000, expenses: 286000 - put_aside, invested: 0, investment_fees: 0, put_aside, left_over: put_aside, put_aside_bp: null, left_over_bp: null,
})

describe('year review', () => {
  it('folds the categories after the fifth into one row', () => {
    const items = [9, 8, 7, 6, 5, 4, 3].map((v, i) => ({ category_id: `c${i}`, spent: v * 100, previous: 50 }))
    items.push({ category_id: 'gone', spent: 0, previous: 900 })
    const { shown, others } = topCategories(items)
    expect(shown.map((c) => c.category_id)).toEqual(['c0', 'c1', 'c2', 'c3', 'c4'])
    expect(others).toEqual({ count: 2, spent: 700, previous: 100 })
    expect(topCategories(items.slice(0, 3)).others).toBeNull()
  })

  it('pads a year not over yet to twelve months', () => {
    const bars = monthBars([{ start: '2026-01-01', summary: summary(120000) }, { start: '2026-02-01', summary: summary(-31000) }], 2026)
    expect(bars).toHaveLength(12)
    expect(bars[1]).toEqual({ start: '2026-02-01', put_aside: -31000 })
    expect(bars[11]).toEqual({ start: '2026-12-01', put_aside: null })
  })

  it('compares with the year before', () => {
    expect(changeBP(110, 100)).toBe(1000)
    expect(changeBP(98, 100)).toBe(-200)
    expect(changeBP(5, 0)).toBeNull()
  })

  it('exports one row per month', () => {
    const y = { months: [{ start: '2026-01-01', summary: summary(120000) }, { start: '2026-02-01', summary: summary(-31000) }] } as YearReview
    const lines = yearCSV(y).trim().split(/\r?\n/)
    expect(lines).toHaveLength(3)
    expect(lines[0]).toContain('Messo da parte')
    expect(lines[2]).toContain('-310,00')
  })
})
