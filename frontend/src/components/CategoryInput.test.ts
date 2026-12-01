import { describe, expect, it } from 'vitest'
import type { Category } from '../api/types'
import { categoryLabel, categoryOptions } from './CategoryInput'

const cat = (id: string, name: string, parent: string | null = null, system: string | null = null): Category =>
  ({ id, name, parent_id: parent, system_key: system, color: '#000000', icon: 'tag', sort_order: 0, transaction_count: 0, last_used: null }) as Category

const all = [
  cat('cibo', 'Cibo'),
  cat('spesa', 'Spesa', 'cibo'),
  cat('risto', 'Ristoranti', 'cibo'),
  cat('casa', 'Casa'),
  cat('cond', 'Spese condominiali', 'casa'),
  cat('inv', 'Investimenti', null, 'investments'),
  cat('fees', 'Spese di gestione', 'inv', 'investment_fees'),
  cat('cb', 'Cashback', null, 'cashback'),
  cat('sv', 'Svago'),
]
const ids = (q: string, withFees = false) => categoryOptions(all, q, withFees).map((o) => o.category?.id ?? 'none')

describe('categoryOptions', () => {
  it('lists everything pickable, parents before children, with none first', () => {
    expect(ids('')).toEqual(['none', 'cibo', 'spesa', 'risto', 'casa', 'cond', 'cb', 'sv'])
  })
  it('offers Spese di gestione under Investimenti only with withFees', () => {
    expect(ids('', true)).toEqual(['none', 'cibo', 'spesa', 'risto', 'casa', 'cond', 'fees', 'cb', 'sv'])
  })
  it('leaves out none when a category is required (a budget)', () => {
    expect(categoryOptions(all.filter((c) => !c.system_key), '', false, true).map((o) => o.category?.id ?? 'none')).toEqual(['cibo', 'spesa', 'risto', 'casa', 'cond', 'sv'])
  })
  it('keeps the children of a parent that matches', () => {
    expect(ids('cibo')).toEqual(['cibo', 'spesa', 'risto'])
  })
  it('finds a child by its name, with its parent beside it', () => {
    const o = categoryOptions(all, 'risto')
    expect(o.map((x) => x.category?.id)).toEqual(['risto'])
    expect(o[0]!.parent?.name).toBe('Cibo')
  })
  it('ignores case and accents', () => {
    expect(ids('SPÈ', true)).toEqual(['spesa', 'cond', 'fees'])
  })
})

describe('categoryLabel', () => {
  it('names a subcategory with its parent', () => {
    expect(categoryLabel(all[2], all)).toBe('Cibo › Ristoranti')
    expect(categoryLabel(all[0], all)).toBe('Cibo')
  })
})
