import { describe, expect, it } from 'vitest'
import { listRange } from './listRange'

const month = { kind: 'month' as const, value: '2026-10' }

describe('listRange', () => {
  it('is the chosen period with no search', () => {
    expect(listRange({ period: month, search: '' })).toEqual({ from: '2026-10-01', to: '2026-10-31' })
  })

  it('is the whole history while searching (issue #240)', () => {
    expect(listRange({ period: month, search: 'pizzeria' })).toEqual({})
  })

  it('takes blank text as no search', () => {
    expect(listRange({ period: month, search: '   ' })).toEqual({ from: '2026-10-01', to: '2026-10-31' })
  })

  it("keeps a budget's own dates, a filter of their own, while searching", () => {
    const own = { from: '2026-10-15', to: '2027-01-14' }
    expect(listRange({ period: month, search: '', own })).toEqual(own)
    expect(listRange({ period: month, search: 'pizzeria', own })).toEqual(own)
  })

  it('is the whole history of an account or merchant opened from its page', () => {
    expect(listRange({ period: month, search: '', whole: true })).toEqual({})
  })
})
