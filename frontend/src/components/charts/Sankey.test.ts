import { describe, expect, it } from 'vitest'
import { nodePadding, visibleLabels } from './Sankey'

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
