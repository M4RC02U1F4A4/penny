import { describe, expect, it } from 'vitest'
import { rules, sheet, sheets } from './sheets.test-util'

describe('touch screens (issue #202)', () => {
  it('apply :hover only where the pointer can hover, or a touched row stays highlighted', () => {
    const stray = sheets.flatMap(({ file, css }) =>
      rules(css)
        .filter((r) => r.selector.includes(':hover') && !r.within.some((w) => /@media[^{]*\(hover:\s*hover\)/.test(w)))
        .map((r) => `${file}: ${r.selector}`),
    )
    expect(stray).toEqual([])
  })
  it('show no scrollbar on a phone', () => {
    const phone = rules(sheet('phone.css')).filter((r) => r.within.some((w) => w.includes('max-width: 760px')))
    expect(phone.some((r) => r.selector === '*')).toBe(true)
    expect(phone.some((r) => r.selector === '*::-webkit-scrollbar')).toBe(true)
  })
})
