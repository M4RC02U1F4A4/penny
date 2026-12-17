import { describe, expect, it } from 'vitest'
import type { Account, Goal } from '../api/types'
import { freeOf, goalShare, goalStatus, goalWhere } from './goals'

const goal = (g: Partial<Goal>): Goal => ({
  id: 'g', name: 'Vacanza', target: 400000, due: null, icon: 'plane', color: '#61c9ea', kind: 'pot', account_ids: [], since: null,
  account_id: 'risparmio', archived: false, archived_on: null, created_at: '', updated_at: '', saved: 120000, missing: 280000, pace: 40000,
  needed: null, expected_bp: null, status: 'open', ...g,
})
const accounts = [{ id: 'risparmio', name: 'Conto risparmio' }, { id: 'deposito', name: 'Conto deposito' }] as Account[]

describe('goals', () => {
  it('says where the money is and by when', () => {
    expect(goalWhere(goal({ due: '2027-08-31' }), accounts, 2026)).toBe('salvadanaio in Conto risparmio · entro agosto 2027')
    expect(goalWhere(goal({ kind: 'accounts', account_id: null, account_ids: ['deposito'], since: '2026-10-01' }), accounts, 2026))
      .toBe('Conto deposito · dal 1 ott · senza scadenza')
  })

  it('says whether the pace is enough', () => {
    expect(goalStatus(goal({ status: 'on_track', needed: 35000 }))).toEqual({ text: 'in linea · 400\u00a0€/mese, ne servono 350\u00a0€', tone: 'up' })
    expect(goalStatus(goal({ status: 'behind', pace: -500, needed: 41000 })).text).toBe('indietro · 0\u00a0€/mese, ne servono 410\u00a0€')
    expect(goalStatus(goal({ status: 'open' })).text).toBe('')
  })

  it('leaves free what the pots do not hold', () => {
    expect(freeOf(840000, [goal({}), goal({ saved: 425000 }), goal({ saved: 10000, archived: true })])).toBe(295000)
    expect(goalShare(goal({ saved: 500000 }))).toBe(100)
    expect(goalShare(goal({ saved: -1 }))).toBe(0)
  })
})
