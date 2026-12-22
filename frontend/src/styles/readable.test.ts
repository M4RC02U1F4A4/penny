import { describe, expect, it } from 'vitest'
import { rules, sheet } from './sheets.test-util'

const body = (file: string, selector: string, within?: string) =>
  rules(sheet(file))
    .filter((r) => r.selector === selector && (!within || r.within.some((w) => w.includes(within))))
    .map((r) => r.body)
    .join(';')

const z = (css: string) => Number(css.match(/z-index:\s*(\d+)/)?.[1])

/** The contrast of two #rrggbb colours (WCAG). */
function contrast(a: string, b: string): number {
  const lum = (hex: string) =>
    [1, 3, 5]
      .map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
      .map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4))
      .reduce((s, v, i) => s + v * [0.2126, 0.7152, 0.0722][i]!, 0)
  const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p)
  return (x! + 0.05) / (y! + 0.05)
}

describe('what a phone shows can be read and tapped (issue #269)', () => {
  it('a sheet opened from the header lies over the bottom bar', () => {
    const header = z(body('phone.css', '.top.mh-top:has(.sheet-scrim, .fmenu-scrim)'))
    expect(header).toBeGreaterThan(z(body('phone.css', '.phone-nav', '760px')))
  })
  it('the first column of a report stays while the months scroll', () => {
    expect(body('reports.css', '.rep-table th:first-child, .rep-table td:first-child:not([colspan])', '760px')).toMatch(/position:\s*sticky/)
  })
  it.each([':root', ":root[data-theme='dark']"])('the greys of %s stand out from the cards', (root) => {
    const css = body('tokens.css', root)
    const token = (name: string) => css.match(new RegExp(`--${name}:\\s*(#[0-9a-f]{6})`))![1]!
    expect(contrast(token('s'), token('container'))).toBeGreaterThanOrEqual(4.5)
    expect(contrast(token('t'), token('container'))).toBeGreaterThanOrEqual(3.5)
  })
})
