import { describe, expect, it } from 'vitest'
import { matchOptions, type MenuOption } from './FilterMenu'

const options: MenuOption[] = [
  { value: '', label: 'Tutte', pinned: true },
  { value: 'none', label: 'Senza categoria', pinned: true },
  { value: 'cibo', label: 'Cibo' },
  { value: 'spesa', label: 'Spesa', parent: 'cibo' },
  { value: 'ristoranti', label: 'Ristoranti', parent: 'cibo' },
  { value: 'casa', label: 'Casa' },
  { value: 'perche', label: 'Perché no' },
]

describe('the search of a filter menu (issue #181)', () => {
  it('keeps every option without a query', () => {
    expect(matchOptions(options, '').map((o) => o.value)).toEqual(['', 'none', 'cibo', 'spesa', 'ristoranti', 'casa', 'perche'])
  })
  it('keeps the pinned ones and those that match, a sub with its parent', () => {
    expect(matchOptions(options, 'risto').map((o) => o.value)).toEqual(['', 'none', 'cibo', 'ristoranti'])
  })
  it('ignores case and accents', () => {
    expect(matchOptions(options, 'PERCHE').map((o) => o.value)).toEqual(['', 'none', 'perche'])
    expect(matchOptions(options, 'casa').map((o) => o.value)).toEqual(['', 'none', 'casa'])
  })
  it('keeps a parent that matches without its subs', () => {
    expect(matchOptions(options, 'cibo').map((o) => o.value)).toEqual(['', 'none', 'cibo'])
  })
})
