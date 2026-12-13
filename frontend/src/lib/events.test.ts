import { describe, expect, it } from 'vitest'
import { canGoInEvent, eventSegments, eventWhen } from './events'

const ev = (start: string | null, end: string | null, state: string) => ({ start, end, state })

describe('eventWhen', () => {
  it('says when an event is, and where it stands', () => {
    expect(eventWhen(ev('2026-11-20', null, 'ongoing'), '2026-12-18')).toBe('dal 20 novembre · in corso')
    expect(eventWhen(ev('2027-07-03', '2027-07-10', 'upcoming'), '2026-12-18')).toBe('3 – 10 luglio 2027 · tra 197 giorni')
    expect(eventWhen(ev('2026-11-14', '2026-11-16', 'ended'), '2026-12-18')).toBe('14 – 16 novembre · concluso')
    expect(eventWhen(ev('2026-11-28', '2026-12-03', 'ended'), '2026-12-18')).toBe('28 novembre – 3 dicembre · concluso')
    expect(eventWhen(ev(null, null, 'ongoing'), '2026-12-18')).toBe('nessuna data · in corso')
    expect(eventWhen(ev(null, '2026-12-24', 'ongoing'), '2026-12-18')).toBe('fino al 24 dicembre · in corso')
  })
})

describe('eventSegments', () => {
  const colors = new Map([['viaggi', '#0ea5e9'], ['cibo', '#6ad28a']])
  const color = (id: string | null) => (id ? colors.get(id) ?? '#888888' : '#888888')
  it('splits the bar by category, on the scale of the budget', () => {
    expect(eventSegments({ amount: 150000, spent: 47000, categories: [{ category_id: 'viaggi', spent: 42000 }, { category_id: 'cibo', spent: 5000 }] }, color))
      .toEqual([{ color: '#0ea5e9', width: 28 }, { color: '#6ad28a', width: 3.3 }])
  })
  it('fills the bar when the event is over its budget', () => {
    expect(eventSegments({ amount: 40000, spent: 45280, categories: [{ category_id: 'viaggi', spent: 20000 }, { category_id: 'cibo', spent: 25280 }] }, color))
      .toEqual([{ color: '#0ea5e9', width: 44.2 }, { color: '#6ad28a', width: 55.8 }])
  })
  it('leaves out categories with nothing spent', () => {
    expect(eventSegments({ amount: 1000, spent: 0, categories: [{ category_id: 'cibo', spent: -200 }] }, color)).toEqual([])
  })
})

describe('canGoInEvent', () => {
  const cash = new Set(['corrente'])
  const spesa = { transfer_id: null, split_id: null, cashback_of: null, fee_cost_account_id: null, account_id: 'corrente' }
  it('takes an income or expense of a cash account', () => {
    expect(canGoInEvent(spesa, cash)).toBe(true)
  })
  it('leaves out transfers, splits, cashbacks, management costs, drafts without account and other accounts', () => {
    expect(canGoInEvent({ ...spesa, transfer_id: 'g' }, cash)).toBe(false)
    expect(canGoInEvent({ ...spesa, split_id: 's' }, cash)).toBe(false)
    expect(canGoInEvent({ ...spesa, cashback_of: 'x' }, cash)).toBe(false)
    expect(canGoInEvent({ ...spesa, fee_cost_account_id: 'fondo' }, cash)).toBe(false)
    expect(canGoInEvent({ ...spesa, account_id: null }, cash)).toBe(false)
    expect(canGoInEvent({ ...spesa, account_id: 'fondo' }, cash)).toBe(false)
  })
})
