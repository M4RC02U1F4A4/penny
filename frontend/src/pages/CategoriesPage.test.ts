import { describe, expect, it } from 'vitest'
import type { Category } from '../api/types'
import { reorderSiblings } from './CategoriesPage'

const cat = (id: string, parent_id: string | null, sort_order: number) => ({ id, parent_id, sort_order, name: id }) as unknown as Category

describe('reorderSiblings', () => {
  it('moves the siblings within their places and renumbers them', () => {
    const all = [cat('casa', null, 0), cat('affitto', 'casa', 0), cat('spesa', null, 1), cat('svago', null, 2)]
    const out = reorderSiblings(all, ['svago', 'casa', 'spesa'])
    expect(out.map((c) => [c.id, c.sort_order])).toEqual([['svago', 0], ['affitto', 0], ['casa', 1], ['spesa', 2]])
    expect(all[0]!.sort_order).toBe(0)
  })
})
