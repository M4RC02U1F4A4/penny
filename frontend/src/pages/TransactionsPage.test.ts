import { describe, expect, it } from 'vitest'
import type { Transaction } from '../api/types'
import { withFeesUnderTransfers } from './TransactionsPage'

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
