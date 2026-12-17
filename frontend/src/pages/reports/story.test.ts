import { describe, expect, it } from 'vitest'
import type { YearReview } from '../../api/types'
import { hideNotice, noticeHidden, storyCards, storyYear } from './story'

describe('year story', () => {
  it('tells the current year from 15 December and the last one in January', () => {
    expect(storyYear('2026-12-14')).toBeNull()
    expect(storyYear('2026-12-15')).toBe(2026)
    expect(storyYear('2026-12-31')).toBe(2026)
    expect(storyYear('2027-01-01')).toBe(2026)
    expect(storyYear('2027-01-31')).toBe(2026)
    expect(storyYear('2027-02-01')).toBeNull()
  })

  it('leaves out the cards with nothing to tell', () => {
    const empty = { investments: null, recurring: { series: [] }, budgets: { items: [] } } as unknown as YearReview
    expect(storyCards(empty)).toEqual(['putAside', 'where', 'numbers'])
    const full = {
      investments: { accounts: [] },
      recurring: { series: [{ series_id: 's', total: 100 }] },
      budgets: { items: [{ budget_id: 'b', periods: 12, over: 0 }] },
    } as unknown as YearReview
    expect(storyCards(full)).toEqual(['putAside', 'where', 'investments', 'recurring', 'budgets', 'numbers'])
  })

  it('remembers a hidden notice per year', () => {
    expect(noticeHidden(2026)).toBe(false)
    hideNotice(2026)
    expect(noticeHidden(2026)).toBe(true)
    expect(noticeHidden(2027)).toBe(false)
  })
})
