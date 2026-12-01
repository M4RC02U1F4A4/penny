import { describe, expect, it } from 'vitest'
import { recurringSummary } from './recurringCosts'

const s = (id: string, kind: string, amount: number, category: string | null, to: string | null = null) => ({ id, kind, amount, category_id: category, to_account_id: to })

describe('recurringSummary', () => {
  it('adds up a year of recurring money by kind and by top category', () => {
    const series = [s('treno', 'transaction', -5800, 'trasporti'), s('luce', 'transaction', -7920, 'bollette'), s('auto', 'transaction', -45000, 'assicurazioni'),
      s('stipendio', 'transaction', 286000, 'stipendio'), s('pensione', 'transfer', 20000, null, 'fondo'), s('giroconto', 'transfer', 5000, null, 'carta')]
    const costs = [{ series_id: 'treno', occurrences: 12, total: -69600 }, { series_id: 'luce', occurrences: 6, total: -47520 },
      { series_id: 'auto', occurrences: 1, total: -45000 }, { series_id: 'stipendio', occurrences: 12, total: 3432000 },
      { series_id: 'pensione', occurrences: 12, total: 240000 }, { series_id: 'giroconto', occurrences: 12, total: 60000 }]
    const parent = (id: string | null) => (id === 'bollette' ? 'casa' : id)
    const investment = (id: string | null) => id === 'fondo'
    const r = recurringSummary(series, costs, parent, investment)
    expect(r.expenses).toBe(162120)
    expect(r.monthly).toBe(13510)
    expect(r.count).toBe(3)
    expect(r.income).toBe(3432000)
    expect(r.invested).toBe(240000)
    expect(r.byCategory).toEqual([{ categoryId: 'trasporti', total: 69600 }, { categoryId: 'casa', total: 47520 }, { categoryId: 'assicurazioni', total: 45000 }])
    expect(r.dearest.map((d) => [d.seriesId, d.yearly, d.monthly])).toEqual([['treno', 69600, 5800], ['luce', 47520, 3960], ['auto', 45000, 3750]])
  })
})
