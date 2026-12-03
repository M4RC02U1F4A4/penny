import { describe, expect, it } from 'vitest'
import type { OwedItem, OwedShare } from '../api/types'
import { byPerson, equalShare, matchingShares, openOwed, owedRows, waitingDays } from './owed'

const share = (o: Partial<OwedShare>): OwedShare => ({
  id: 's', expense_id: 'e', person: 'Carla', amount: 4000, status: 'open', refund_id: null, forgiven_on: null, ...o,
})
const item = (o: Partial<OwedItem> & { date?: string; desc?: string }): OwedItem => ({
  ...share(o),
  expense: { id: o.expense_id ?? 'e', account_id: 'cc', date: o.date ?? '2026-11-12', amount: -12000, description: '', merchant_name: o.desc ?? 'Pizzeria Il Forno', category_id: null },
})

describe('the shares others owe back of an expense (issue #200)', () => {
  it('splits in equal parts counting you too', () => {
    expect(equalShare(12000, 2)).toBe(4000)
    // What is left over by a cent stays yours.
    expect(equalShare(10000, 2)).toBe(3333)
    expect(equalShare(5000, 0)).toBe(0)
  })
  it('sums what is still to come back', () => {
    expect(openOwed([share({ amount: 4000 }), share({ amount: 2500, status: 'received' }), share({ amount: 1000, status: 'forgiven' }), share({ amount: 500 })])).toBe(4500)
  })
  it('reads the typed rows, trimming the names and leaving out the empty ones', () => {
    expect(owedRows([{ person: ' Carla ', amount: '40' }, { person: '', amount: '' }, { person: 'Luca', amount: '25,50' }])).toEqual({
      ok: true,
      items: [{ person: 'Carla', amount: 4000 }, { person: 'Luca', amount: 2550 }],
    })
  })
  it('refuses a row with a name and no amount, or an amount and no name', () => {
    expect(owedRows([{ person: 'Carla', amount: '' }])).toEqual({ ok: false, bad: [0] })
    expect(owedRows([{ person: 'Carla', amount: '40' }, { person: '', amount: '10' }])).toEqual({ ok: false, bad: [1] })
    expect(owedRows([{ person: 'Carla', amount: '-5' }])).toEqual({ ok: false, bad: [0] })
  })
})

describe('the Da ricevere list (issue #200)', () => {
  it('groups the shares by person, with their total', () => {
    const g = byPerson([item({ id: 'a', person: 'Luca', amount: 4000 }), item({ id: 'b', person: 'Carla', amount: 4000 }), item({ id: 'c', person: 'Luca', amount: 2500 })])
    expect(g.map((p) => [p.person, p.total, p.items.map((i) => i.id)])).toEqual([
      ['Carla', 4000, ['b']],
      ['Luca', 6500, ['a', 'c']],
    ])
  })
  it('counts the days of waiting from the expense', () => {
    expect(waitingDays('2026-11-06', '2026-12-03')).toBe(27)
    expect(waitingDays('2026-12-03', '2026-12-03')).toBe(0)
  })
  it('offers, for an income, the open shares of the same amount, the nearest first', () => {
    const items = [item({ id: 'a', amount: 4000, date: '2026-10-01' }), item({ id: 'b', amount: 2500 }), item({ id: 'c', amount: 4000, date: '2026-11-20' })]
    expect(matchingShares(items, 4000, '2026-11-25').map((i) => i.id)).toEqual(['c', 'a'])
    expect(matchingShares(items, 999, '2026-11-25')).toEqual([])
  })
})
