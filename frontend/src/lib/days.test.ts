import { describe, expect, it } from 'vitest'
import type { Transaction } from '../api/types'
import { groupDays, withFeesUnderTransfers } from './days'

const tx = (id: string, transfer_id: string | null = null, leg: string | null = null) => ({ id, transfer_id, leg }) as unknown as Transaction

describe('withFeesUnderTransfers', () => {
  it('puts a fee right under its transfer, nested', () => {
    // newest first: the fee leg has the higher id, so it comes first
    const rows = withFeesUnderTransfers([tx('a'), tx('fee', 'x', 'fee'), tx('out', 'x', 'out'), tx('b')])
    expect(rows.map((r) => [r.t.id, r.nested])).toEqual([['a', false], ['out', false], ['fee', true], ['b', false]])
  })
  it('leaves a fee alone when its transfer is not in the list', () => {
    const rows = withFeesUnderTransfers([tx('fee', 'x', 'fee'), tx('b')])
    expect(rows.map((r) => [r.t.id, r.nested])).toEqual([['fee', false], ['b', false]])
  })
})

describe('splits in a list (issue #140)', () => {
  const part = (id: string, split: string) => ({ id, transfer_id: null, leg: null, split_id: split }) as unknown as Transaction
  it('heads a split with one row and nests its parts under it', () => {
    const rows = withFeesUnderTransfers([tx('a'), part('p2', 's'), part('p1', 's'), tx('b')])
    expect(rows.map((r) => [r.t.id, r.nested, !!r.splitHead])).toEqual([
      ['a', false, false], ['p2', false, true], ['p2', true, false], ['p1', true, false], ['b', false, false],
    ])
  })
})

describe('a split under a filter (issue #147)', () => {
  const part = (id: string, amount: number) =>
    ({ id, transfer_id: null, leg: null, split_id: 's', amount, split: { amount: -8640, part_ids: ['p1', 'p2', 'p3'] } }) as unknown as Transaction
  it('heads only the parts in the list with their sum', () => {
    const head = withFeesUnderTransfers([part('p2', -1800)])[0]!
    expect(head.splitHead).toBe(true)
    expect(head.shown).toEqual({ count: 1, amount: -1800 })
  })
  it('heads every part with the whole payment', () => {
    const head = withFeesUnderTransfers([part('p3', -600), part('p2', -1800), part('p1', -6240)])[0]!
    expect(head.shown).toEqual({ count: 3, amount: -8640 })
  })
})

const row = (id: string, amount: number, extra: Partial<Transaction> = {}) =>
  ({ id, date: '2026-12-01', amount, draft: false, transfer_id: null, leg: null, split_id: null, ...extra }) as unknown as Transaction

describe('drafts in a day (issue #166)', () => {
  it('lists a draft but leaves it out of the day total', () => {
    const days = groupDays([row('a', -420, { draft: true }), row('b', -1000)], false)
    expect(days.map((d) => [d.date, d.items.map((t) => t.id), d.total])).toEqual([['2026-12-01', ['a', 'b'], -1000]])
  })
})

describe('groupDays', () => {
  it('groups consecutive items by date with their total', () => {
    const items = [row('a', -6258, { date: '2026-12-02' }), row('b', -3800), row('c', 2490)]
    expect(groupDays(items, false).map((d) => [d.date, d.total, d.items.length])).toEqual([
      ['2026-12-02', -6258, 1],
      ['2026-12-01', -1310, 2],
    ])
  })
  it('gives nothing for no items', () => {
    expect(groupDays([], false)).toEqual([])
  })
  it('counts a transfer only in one account’s list, and its fee always', () => {
    const items = [row('out', -10000, { transfer_id: 'x', leg: 'out' }), row('in', 10000, { transfer_id: 'x', leg: 'in' }), row('fee', -100, { transfer_id: 'x', leg: 'fee' })]
    expect(groupDays(items, false)[0]!.total).toBe(-100)
    expect(groupDays(items.filter((t) => t.leg !== 'in'), true)[0]!.total).toBe(-10100)
  })
})

describe('a split payment in a day (issue #216)', () => {
  // 60,00 at Supermercato, split in 40,00 and 20,00, newest first.
  const split = { amount: -6000, part_ids: ['p1', 'p2'], parts: [], merchant_name: 'Supermercato', description: null } as unknown as Transaction['split']
  const items = [row('p2', -2000, { split_id: 's', split }), row('p1', -4000, { split_id: 's', split })]

  it('totals the day once', () => {
    expect(groupDays(items, true).map((d) => d.total)).toEqual([-6000])
    expect(groupDays(items, false).map((d) => d.total)).toEqual([-6000])
  })
  it('draws the parts as ordinary rows outside Movimenti', () => {
    const rows = withFeesUnderTransfers(items, false)
    expect(rows.map((r) => [r.t.id, r.t.amount, r.nested, !!r.splitHead])).toEqual([
      ['p1', -4000, false, false],
      ['p2', -2000, false, false],
    ])
    expect(new Set(rows.map((r) => r.t.id)).size).toBe(rows.length)
  })
  it('keeps the head row in Movimenti', () => {
    expect(withFeesUnderTransfers(items).map((r) => !!r.splitHead)).toEqual([true, false, false])
  })
})
