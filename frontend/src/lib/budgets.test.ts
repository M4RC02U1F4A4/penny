import { describe, expect, it } from 'vitest'
import { budgetBar, budgetsDeletedWith, carrySource, movementsOf, needsAttention, nextDue, nextPeriodStart, otherBudgets, periodName, periodShort, periodStartOf, periodTag, sparkPeriods, withAmount } from './budgets'

describe('budget periods', () => {
  it('finds the period that contains a day', () => {
    expect(periodStartOf('month', '2026-12-18')).toBe('2026-12-01')
    expect(periodStartOf('quarter', '2026-11-30')).toBe('2026-10-01')
    expect(periodStartOf('quarter', '2026-01-01')).toBe('2026-01-01')
    expect(periodStartOf('year', '2026-07-14')).toBe('2026-01-01')
  })
  it('finds the next period', () => {
    expect(nextPeriodStart('month', '2026-12-18')).toBe('2027-01-01')
    expect(nextPeriodStart('quarter', '2026-11-30')).toBe('2027-01-01')
    expect(nextPeriodStart('quarter', '2026-05-02')).toBe('2026-07-01')
    expect(nextPeriodStart('year', '2026-07-14')).toBe('2027-01-01')
  })
  it('names the period of a row', () => {
    expect(periodTag('month', '2026-12-01', '2026-12-31')).toBe('mensile')
    expect(periodTag('quarter', '2026-10-01', '2026-12-31')).toBe('trimestrale · ott–dic')
    expect(periodTag('year', '2026-01-01', '2026-12-31')).toBe('annuale')
    expect(periodTag('custom', '2026-11-01', '2026-12-31')).toBe('1 nov – 31 dic')
  })
  it('names a period by its start, with the year', () => {
    expect(periodName('month', '2026-12-01')).toBe('dicembre 2026')
    expect(periodName('quarter', '2026-10-01')).toBe('ott–dic 2026')
    expect(periodName('year', '2027-01-01')).toBe('2027')
    expect(periodName('custom', '2026-03-10')).toBe('marzo 2026')
  })
  it('names a period in short, under its bar', () => {
    expect(periodShort('month', '2026-11-01', '2026-11-30')).toBe('nov')
    expect(periodShort('quarter', '2026-10-01', '2026-12-31')).toBe('ott–dic')
    expect(periodShort('year', '2026-01-01', '2026-12-31')).toBe('2026')
    expect(periodShort('custom', '2026-03-10', '2026-05-20')).toBe('mar–mag')
  })
})

describe('budget amounts', () => {
  it('adds an amount from a period on, replacing one from the same period', () => {
    const start = [{ from: '2026-12-01', amount: 40000, reset_carry: false }]
    expect(withAmount(start, '2027-01-01', 45000)).toEqual([...start, { from: '2027-01-01', amount: 45000, reset_carry: false }])
    expect(withAmount(start, '2026-12-01', 30000)).toEqual([{ from: '2026-12-01', amount: 30000, reset_carry: false }])
    expect(withAmount(start, '2027-01-01', 40000, true)).toEqual([...start, { from: '2027-01-01', amount: 40000, reset_carry: true }])
  })
})

describe('budget bar', () => {
  it('fills the spent part and marks today', () => {
    expect(budgetBar({ available: 46000, spent: 24830, upcoming: 0, elapsed_bp: 5806 })).toEqual({ fill: 54, overFrom: null, soon: 0, today: 58 })
  })
  it('hatches beyond the available when over', () => {
    expect(budgetBar({ available: 7000, spent: 9500, upcoming: 0, elapsed_bp: 5806 })).toEqual({ fill: 100, overFrom: 74, soon: 0, today: 58 })
    expect(budgetBar({ available: -500, spent: 1000, upcoming: 0, elapsed_bp: null })).toEqual({ fill: 100, overFrom: 0, soon: 0, today: null })
  })
  it('is all hatched when the carry-over already ate the budget', () => {
    expect(budgetBar({ available: -1900, spent: 0, upcoming: 0, elapsed_bp: 323 })).toEqual({ fill: 100, overFrom: 0, soon: 0, today: 3 })
  })
  it('shows the upcoming payments after the spent part, within the bar', () => {
    expect(budgetBar({ available: 6000, spent: 4598, upcoming: 1299, elapsed_bp: 5806 })).toEqual({ fill: 77, overFrom: null, soon: 22, today: 58 })
    expect(budgetBar({ available: 6000, spent: 5500, upcoming: 1299, elapsed_bp: 5806 }).soon).toBe(8)
  })
  it('stays empty when nothing is spent or refunds exceed expenses', () => {
    expect(budgetBar({ available: 6000, spent: -300, upcoming: 0, elapsed_bp: null }).fill).toBe(0)
    expect(budgetBar({ available: 0, spent: 0, upcoming: 0, elapsed_bp: null }).fill).toBe(0)
  })
})

describe('otherBudgets', () => {
  const b = (id: string, start: string, archived = false, period = 'month', end: string | null = null) => ({ id, start, archived, period, end })
  it('lists the budgets the month does not show: not started yet, and archived', () => {
    const all = [b('cibo', '2026-10-01'), b('svago', '2027-01-01'), b('viaggi', '2026-12-20', false, 'custom', '2027-01-10'), b('casa', '2026-10-01', true), b('regali', '2026-11-01', false, 'custom', '2026-11-30')]
    const got = otherBudgets(all, new Set(['cibo']), '2026-12-18')
    expect(got.upcoming.map((x) => x.id)).toEqual(['viaggi', 'svago'])
    expect(got.archived.map((x) => x.id)).toEqual(['casa'])
  })
})

describe('needsAttention', () => {
  it('keeps the budgets above pace or over, the worst first', () => {
    const s = (budget_id: string, status: string, left: number) => ({ budget_id, status, left })
    const got = needsAttention([s('cibo', 'on_track', 100), s('svago', 'above_pace', 17), s('abbigliamento', 'over', -25), s('casa', 'closed', -5)])
    expect(got.map((x) => x.budget_id)).toEqual(['abbigliamento', 'casa', 'svago'])
  })
})

describe('next payment of a budget (issue #144)', () => {
  const due = [
    { date: '2026-11-03', amount: -50000 },
    { date: '2026-11-12', amount: -4000 },
    { date: '2026-11-28', amount: -8000 },
  ]
  it('is the first one due today or later', () => {
    expect(nextDue(due, '2026-11-05')?.date).toBe('2026-11-12')
    expect(nextDue(due, '2026-11-12')?.date).toBe('2026-11-12')
  })
  it('falls back to the earliest pending one when all are past', () => {
    expect(nextDue(due, '2026-11-29')?.date).toBe('2026-11-03')
    expect(nextDue([], '2026-11-29')).toBeUndefined()
  })
})

describe('budgets deleted with a category (issue #143)', () => {
  const categories = [{ id: 'svago', parent_id: null }, { id: 'cinema', parent_id: 'svago' }, { id: 'casa', parent_id: null }]
  const budgets = [{ category_id: 'svago' }, { category_id: 'cinema' }, { category_id: 'casa' }]
  it('counts the budgets of the category and of its subcategories', () => {
    expect(budgetsDeletedWith('svago', budgets, categories)).toBe(2)
    expect(budgetsDeletedWith('cinema', budgets, categories)).toBe(1)
    expect(budgetsDeletedWith('casa', [], categories)).toBe(0)
  })
})

describe('the movements of a budget row (issue #142)', () => {
  it('opens a month or a year as the shared period', () => {
    expect(movementsOf('month', '2026-11-01', '2026-11-30')).toEqual({ period: { kind: 'month', value: '2026-11' } })
    expect(movementsOf('year', '2026-01-01', '2026-12-31')).toEqual({ period: { kind: 'year', value: '2026' } })
  })
  it('opens a quarter or custom dates as a range of their own', () => {
    expect(movementsOf('quarter', '2026-10-01', '2026-12-31')).toEqual({ from: '2026-10-01', to: '2026-12-31' })
    expect(movementsOf('custom', '2026-11-15', '2027-01-10')).toEqual({ from: '2026-11-15', to: '2027-01-10' })
  })
})

describe('the budget card of the D3 style (issue #171)', () => {
  it('shows 6 months, 4 quarters or 2 years in the small chart, none for custom dates', () => {
    expect(sparkPeriods('month')).toBe(6)
    expect(sparkPeriods('quarter')).toBe(4)
    expect(sparkPeriods('year')).toBe(2)
    expect(sparkPeriods('custom')).toBe(0)
  })
  it('names the period a carry comes from', () => {
    expect(carrySource('quarter', '2026-10-01')).toBe('lug–set')
    expect(carrySource('month', '2026-12-01')).toBe('nov')
    expect(carrySource('month', '2026-01-01')).toBe('dic')
    expect(carrySource('year', '2026-01-01')).toBe('2025')
    expect(carrySource('custom', '2026-03-10')).toBeNull()
  })
})
