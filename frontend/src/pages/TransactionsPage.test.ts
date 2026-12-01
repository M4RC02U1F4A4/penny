import { describe, expect, it } from 'vitest'
import type { Transaction } from '../api/types'
import { groupDays, withFeesUnderTransfers } from './TransactionsPage'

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

describe('drafts in a day (issue #166)', () => {
  const row = (id: string, amount: number, draft: boolean) =>
    ({ id, date: '2026-12-01', amount, draft, transfer_id: null, leg: null }) as unknown as Transaction
  it('lists a draft but leaves it out of the day total', () => {
    const days = groupDays([row('a', -420, true), row('b', -1000, false)], '')
    expect(days.map((d) => [d.date, d.items.map((t) => t.id), d.total])).toEqual([['2026-12-01', ['a', 'b'], -1000]])
  })
})
