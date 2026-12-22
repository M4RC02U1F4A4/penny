import { describe, expect, it } from 'vitest'
import type { YearsReview } from '../../api/types'
import { compared, foldYears, hundred, roundTo, rowHeat, worthParts, yearsChoices, yearsCSV, yearsWindow, type YearColumn } from './years'

const col = (year: number, income: number, expenses: number): YearColumn => ({
  year, from: `${year}-01-01`, to: `${year}-12-31`, partial: false, net_worth: 100000, investments: null,
  summary: { income, expenses, put_aside: income - expenses, invested: 0, investment_fees: 0, left_over: income - expenses, put_aside_bp: 0, left_over_bp: null },
})

describe('the last years side by side (issue #272)', () => {
  it('offers only the numbers of years shorter than the history', () => {
    expect(yearsChoices('2019-03-01', '2026-12-22')).toEqual(['3', '5', 'all'])
    expect(yearsChoices('2024-01-01', '2026-12-22')).toEqual(['all'])
    expect(yearsChoices('2010-01-01', '2026-12-22')).toEqual(['3', '5', '10', 'all'])
    expect(yearsChoices(undefined, '2026-12-22')).toEqual(['all'])
  })

  it('asks for the years chosen, the current one included', () => {
    expect(yearsWindow('5', '2019-03-01', '2026-12-22')).toEqual({ from: 2022, to: 2026 })
    expect(yearsWindow('all', '2019-03-01', '2026-12-22')).toEqual({ from: 2019, to: 2026 })
    expect(yearsWindow('all', '1950-01-01', '2026-12-22')).toEqual({ from: 1977, to: 2026 })
    expect(yearsWindow('all', undefined, '2026-12-22')).toEqual({ from: 2026, to: 2026 })
  })

  it('folds the smaller categories, never a single one', () => {
    const items = [5, 4, 3, 2].map((v, i) => ({ category_id: `c${i}`, spent: [v, v * 2], total: v * 3 }))
    expect(foldYears(items, 2)).toEqual({ shown: items.slice(0, 2), others: { count: 2, spent: [5, 10], total: 15 } })
    expect(foldYears(items, 3)).toEqual({ shown: items, others: null })
  })

  it('darkens a year by where it stands among the others of its row', () => {
    expect(rowHeat([100, 200, 150])).toEqual([0, 1, 0.5])
    expect(rowHeat([100, 100])).toEqual([0, 0])
    expect(rowHeat([0, 200])).toEqual([0, 1])
  })

  it('rounds the parts of 100 so that they make 100', () => {
    expect(roundTo([33.4, 33.3, 33.3], 100)).toEqual([34, 33, 33])
    const h = hundred(col(2025, 30000, 20000), [6667, 6667])!
    expect(h.parts[0]! + h.parts[1]! + h.others + h.putAside).toBe(100)
    expect(h).toMatchObject({ others: 22, putAside: 34, over: 0 })
  })

  it('says by how much a year went over its income, and nothing without one', () => {
    const h = hundred(col(2025, 20000, 25000), [15000])!
    expect(h).toEqual({ parts: [75], others: 50, putAside: 0, over: 25 })
    expect(hundred(col(2025, 0, 5000), [5000])).toBeNull()
  })

  it('draws what raises the net worth and lists what lowers it', () => {
    const y = { net_worth: { start: 10000, end: 11500, opening: 0, gain: -400, fees: 100 }, summary: { put_aside: 2000 } } as YearsReview
    const { up, down } = worthParts(y)
    expect(up.map((p) => p.key)).toEqual(['start', 'putAside'])
    expect(down).toEqual([{ key: 'gain', value: -400 }, { key: 'fees', value: -100 }])
    expect([...up, ...down].reduce((s, p) => s + p.value, 0)).toBe(y.net_worth.end)
  })

  it('compares the whole years the server names', () => {
    const y = { compare: { from: 2024, to: 2025 }, years: [col(2023, 1, 0), col(2024, 2, 0), col(2025, 3, 0), col(2026, 9, 0)] } as YearsReview
    expect(compared(y, (c) => c.summary.income)).toEqual({ from: 2, to: 3 })
    expect(compared({ ...y, compare: null }, (c) => c.year)).toBeNull()
  })

  it('exports one row per year', () => {
    const lines = yearsCSV({ years: [col(2025, 30000, 20000), col(2026, 1000, 3000)] } as YearsReview).trim().split(/\r?\n/)
    expect(lines).toHaveLength(3)
    expect(lines[0]).toContain('Messo da parte')
    expect(lines[2]).toContain('-20,00')
  })
})
