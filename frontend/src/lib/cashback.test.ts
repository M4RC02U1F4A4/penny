import { describe, expect, it } from 'vitest'
import { cashbackCents, foldLateCashbacks, lateCashback } from './cashback'

describe('cashbackCents', () => {
  it('is the share of an expense rounded down to the cent, as banks credit it', () => {
    expect(cashbackCents(-10000, 100)).toBe(100)
    expect(cashbackCents(-4990, 100)).toBe(49)
  })
  it('is nothing on an income', () => {
    expect(cashbackCents(500, 100)).toBe(0)
  })
  it('rounds down odd shares, as the transaction panel shows them', () => {
    expect(cashbackCents(-1, 10000)).toBe(1)
    expect(cashbackCents(-3333, 150)).toBe(49)
    expect(cashbackCents(-99, 100)).toBe(0)
  })
})

describe('lateCashback', () => {
  const expense = { date: '2026-11-30', amount: -10000, cashback_bp: 100, cashback_account_id: 'conto', cashback_transaction_id: 'cb', cashback_date: '2026-12-05' }
  it('describes a cashback credited on another day than its expense', () => {
    expect(lateCashback(expense)).toEqual({ amount: 100, date: '2026-12-05', accountId: 'conto' })
  })
  it('is null when the cashback comes in on the expense day', () => {
    expect(lateCashback({ ...expense, cashback_date: null })).toBeNull()
    expect(lateCashback({ ...expense, cashback_date: '2026-11-30' })).toBeNull()
  })
  it('is null when the cashback rounds to nothing', () => {
    expect(lateCashback({ ...expense, amount: -40, cashback_transaction_id: null })).toBeNull()
  })
})

describe('foldLateCashbacks', () => {
  const t = (id: string, date: string, of: string | null = null) => ({ id, date, cashback_of: of })
  it('drops a cashback whose expense is not on its day in the list', () => {
    const items = [t('cb1', '2026-12-05', 'e1'), t('e2', '2026-12-01'), t('e1', '2026-11-30')]
    expect(foldLateCashbacks(items).map((x) => x.id)).toEqual(['e2', 'e1'])
  })
  it('keeps a cashback that comes in on its expense day', () => {
    const items = [t('e3', '2026-11-25'), t('cb3', '2026-11-25', 'e3')]
    expect(foldLateCashbacks(items).map((x) => x.id)).toEqual(['e3', 'cb3'])
  })
})
