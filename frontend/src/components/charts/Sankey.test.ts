import { describe, expect, it } from 'vitest'
import { cut, nodePadding, visibleLabels } from './Sankey'

describe('nodePadding', () => {
  it('keeps the preferred gap when there is room', () => {
    expect(nodePadding([{ column: 1 }, { column: 1 }, { column: 3 }], 600, 26)).toBe(26)
  })
  it('narrows it for a crowded column, never below 6', () => {
    const many = Array.from({ length: 20 }, () => ({ column: 3 }))
    expect(nodePadding(many, 600, 26)).toBe(12)
    expect(nodePadding(Array.from({ length: 100 }, () => ({ column: 3 })), 600, 26)).toBe(6)
  })
})

describe('visibleLabels', () => {
  it('drops the smaller of two labels that would overlap on the same side', () => {
    const shown = visibleLabels([
      { id: 'big', column: 1, right: false, value: 1000, mid: 100 },
      { id: 'small', column: 1, right: false, value: 10, mid: 115 },
      { id: 'far', column: 1, right: false, value: 5, mid: 200 },
      { id: 'other', column: 3, right: true, value: 5, mid: 110 },
    ])
    expect([...shown].sort()).toEqual(['big', 'far', 'other'])
  })
})

describe('nodePath', () => {
  it('rounds only the free sides', async () => {
    const { nodePath } = await import('./Sankey')
    expect(nodePath(0, 0, 16, 100, true, false, 8)).toBe('M8,0H16V100H8Q0,100 0,92V8Q0,0 8,0Z')
    expect(nodePath(0, 0, 16, 100, false, true, 8)).toBe('M0,0H8Q16,0 16,8V92Q16,100 8,100H0V0Z')
    expect(nodePath(0, 0, 16, 4, true, true, 8)).toBe('M2,0H14Q16,0 16,2V2Q16,4 14,4H2Q0,4 0,2V2Q0,0 2,0Z')
  })
})

it('cuts a name that would run over the next column, never to a stump (issue #269)', () => {
  expect(cut('Casa', 10)).toBe('Casa')
  expect(cut('Manutenzione straordinaria', 14)).toBe('Manutenzione…')
  expect(cut('Manutenzione', -3)).toBe('Manuten…')
})
