import { describe, expect, it } from 'vitest'
import { splitParts } from './splits'

describe('splitParts', () => {
  it('reads the parts and what is left to assign', () => {
    const r = splitParts(8640, [{ category: 'spesa', amount: '62,40' }, { category: 'casa', amount: '18' }, { category: 'svago', amount: '6,00' }])
    expect(r).toEqual({ cents: [6240, 1800, 600], left: 0, ok: true })
  })
  it('is not ready with a part left empty, too few parts, or a remainder', () => {
    expect(splitParts(8640, [{ category: 'spesa', amount: '62,40' }, { category: 'casa', amount: '' }]).ok).toBe(false)
    expect(splitParts(8640, [{ category: 'spesa', amount: '86,40' }]).ok).toBe(false)
    expect(splitParts(8640, [{ category: 'spesa', amount: '60' }, { category: 'casa', amount: '20' }])).toEqual({ cents: [6000, 2000], left: 640, ok: false })
  })
})
