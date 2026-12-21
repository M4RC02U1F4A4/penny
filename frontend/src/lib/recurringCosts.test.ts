import { describe, expect, it } from 'vitest'
import { recurringSummary } from './recurringCosts'

const s = (id: string, kind: string, amount: number, category: string | null, to: string | null = null) => ({ id, kind, amount, account_id: 'corrente', category_id: category, to_account_id: to })

describe('recurringSummary', () => {
  it('adds up a year of recurring money by kind and by top category', () => {
    const series = [s('treno', 'transaction', -5800, 'trasporti'), s('luce', 'transaction', -7920, 'bollette'), s('auto', 'transaction', -45000, 'assicurazioni'),
      s('stipendio', 'transaction', 286000, 'stipendio'), s('pensione', 'transfer', 20000, null, 'fondo'), s('giroconto', 'transfer', 5000, null, 'carta')]
    const costs = [{ series_id: 'treno', occurrences: 12, total: -69600, fees: 0 }, { series_id: 'luce', occurrences: 6, total: -47520, fees: 0 },
      { series_id: 'auto', occurrences: 1, total: -45000, fees: 0 }, { series_id: 'stipendio', occurrences: 12, total: 3432000, fees: 0 },
      { series_id: 'pensione', occurrences: 12, total: 240000, fees: 0 }, { series_id: 'giroconto', occurrences: 12, total: 60000, fees: 0 }]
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

describe('recurringSummary with transfer fees (issue #152)', () => {
  it('counts a cash-to-cash fee as an expense and a management cost with the money invested', () => {
    const series = [
      { id: 'deposito', kind: 'transfer', amount: 20000, account_id: 'corrente', category_id: null, to_account_id: 'conto-deposito' },
      { id: 'pensione', kind: 'transfer', amount: 20000, account_id: 'corrente', category_id: null, to_account_id: 'fondo' },
    ]
    const costs = [
      { series_id: 'deposito', occurrences: 12, total: 240000, fees: -1800 },
      { series_id: 'pensione', occurrences: 12, total: 240000, fees: -1200 },
    ]
    const r = recurringSummary(series, costs, (id) => id, (id) => id === 'fondo')
    expect(r.expenses).toBe(1800)
    expect(r.invested).toBe(241200)
    expect(r.byCategory).toEqual([{ categoryId: null, total: 1800 }])
    expect(r.dearest.map((d) => [d.seriesId, d.yearly])).toEqual([['deposito', 1800]])
    expect(r.count).toBe(1)
  })
})

describe('recurringSummary, money invested (issue #264)', () => {
  it('is what goes from cash to investments minus what comes back', () => {
    const t = (id: string, from: string, to: string) => ({ id, kind: 'transfer', amount: 100, account_id: from, category_id: null, to_account_id: to })
    const series = [t('piano', 'corrente', 'fondo'), t('giro', 'fondo', 'etf'), t('rendita', 'etf', 'corrente')]
    const costs = [{ series_id: 'piano', occurrences: 12, total: 120000, fees: 0 }, { series_id: 'giro', occurrences: 12, total: 60000, fees: 0 },
      { series_id: 'rendita', occurrences: 4, total: 20000, fees: -400 }]
    const r = recurringSummary(series, costs, (id) => id, (id) => id === 'fondo' || id === 'etf')
    expect(r.invested).toBe(120000 - 20000 + 400)
    expect(r.expenses).toBe(0)
  })
})
