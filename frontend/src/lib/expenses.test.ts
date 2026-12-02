import { describe, expect, it } from 'vitest'
import type { Category, CategoryRow } from '../api/types'
import { change, expenseGroups, monthlySpent } from './expenses'

const row = (id: string | null, net: number, parent: string | null = null): CategoryRow => ({ category_id: id, parent_id: parent, net, own: net, out: net, in: 0, buckets: [] })
const cat = (id: string): Category => ({ id, name: id, parent_id: null, system_key: null, color: '#000000', icon: 'tag', sort_order: 0, transaction_count: 0, last_used: null }) as Category

describe('expenseGroups', () => {
  const cats = ['cibo', 'casa', 'svago', 'auto', 'salute', 'regali', 'sport', 'libri'].map(cat)
  it('keeps the six largest top-level expenses and puts the rest together', () => {
    const rows = [row('cibo', -73105), row('spesa', -50000, 'cibo'), row('casa', -42000), row('svago', -12190), row('auto', -16840), row('salute', -9860),
      row('regali', -5000), row('sport', -3000), row('libri', -2000), row('stipendio', 286000), row(null, -1500)]
    const prev = [row('cibo', -77800), row('casa', -42000)]
    const { groups, total, count } = expenseGroups(rows, prev, cats)
    expect(count).toBe(9)
    expect(total).toBe(73105 + 42000 + 12190 + 16840 + 9860 + 5000 + 3000 + 2000 + 1500)
    expect(groups.map((g) => g.id)).toEqual(['cibo', 'casa', 'auto', 'svago', 'salute', 'regali', 'others'])
    expect(groups[6]!.value).toBe(3000 + 2000 + 1500)
    expect(groups[0]!.change).toBe(-6)
    expect(groups[1]!.change).toBe(0)
    expect(groups[2]!.change).toBeNull()
    expect(groups[0]!.members).toEqual(['cibo'])
    expect(groups[6]!.members).toEqual(['sport', 'libri', null])
  })
  it('does not make "others" out of a single category', () => {
    const rows = ['cibo', 'casa', 'svago', 'auto', 'salute', 'regali', 'sport'].map((id, i) => row(id, -(1000 + i)))
    expect(expenseGroups(rows, [], cats).groups.map((g) => g.id)).not.toContain('others')
  })
})

describe('change', () => {
  it('rounds the percent change, null without a previous value', () => {
    expect(change(112, 100)).toBe(12)
    expect(change(5, 0)).toBeNull()
  })
})

describe('monthlySpent', () => {
  const withBuckets = (id: string | null, buckets: [string, number][], parent: string | null = null): CategoryRow => ({ ...row(id, 0, parent), buckets: buckets.map(([start, net]) => ({ start, net })) })
  const rows = [
    withBuckets('cibo', [['2026-10-01', -30000], ['2026-11-01', -29810]]),
    withBuckets('spesa', [['2026-10-01', -20000]], 'cibo'),
    withBuckets('sport', [['2026-11-01', -3000]]),
    withBuckets(null, [['2026-10-01', -1500], ['2026-11-01', 500]]),
  ]
  it('adds up the top-level expenses of the members in each month, 0 where none', () => {
    expect(monthlySpent(rows, ['cibo'], ['2026-09-01', '2026-10-01', '2026-11-01'])).toEqual([0, 30000, 29810])
    expect(monthlySpent(rows, ['sport', null], ['2026-10-01', '2026-11-01'])).toEqual([1500, 3000])
  })
})
