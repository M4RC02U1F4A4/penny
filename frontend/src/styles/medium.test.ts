import { describe, expect, it } from 'vitest'
import { rules, sheet, type Rule } from './sheets.test-util'

// A desktop window between the phone and a wide one (issue #205): the
// cards reflow to the room there is, nothing overlaps or is cut.
const MEDIUM = /min-width:\s*761px\)\s*and\s*\(max-width:\s*1180px/
const NARROW = /min-width:\s*761px\)\s*and\s*\(max-width:\s*960px/

/** The declarations of `selector` within the media query `media`. */
function decl(file: string, media: RegExp, selector: string): string {
  const found = rules(sheet(file)).filter((r: Rule) => r.selector === selector && r.within.some((w) => media.test(w)))
  return found.map((r) => r.body).join(';')
}

describe('a desktop window narrower than 1180 px (issue #205)', () => {
  it('lets the top bar search shrink and the new transaction button keep only its +', () => {
    expect(decl('shell.css', MEDIUM, '.top .search')).toMatch(/flex:\s*0 1/)
    expect(decl('shell.css', MEDIUM, '.top .btn.new-tx')).toMatch(/font-size:\s*0/)
  })
  it('lets the top bar\'s buttons go to a second line rather than past the edge', () => {
    expect(decl('shell.css', MEDIUM, '.top')).toMatch(/flex-wrap:\s*wrap/)
  })
  it('puts the net worth over the month tiles, which sit in one row', () => {
    expect(decl('overview.css', MEDIUM, '.ov-top')).toMatch(/grid-template-columns:\s*minmax\(0, 1fr\)/)
    expect(decl('overview.css', MEDIUM, '.month')).toMatch(/grid-template-columns:\s*repeat\(3/)
  })
  it('stacks the cards at the foot of the overview', () => {
    expect(decl('overview.css', MEDIUM, '.ov-bottom')).toMatch(/grid-template-columns:\s*minmax\(0, 1fr\)/)
  })
  it('drops the six months and the share bar from the expenses table', () => {
    const hidden = rules(sheet('overview.css')).filter((r) => r.within.some((w) => MEDIUM.test(w)) && /display:\s*none/.test(r.body))
    const selectors = hidden.map((r) => r.selector).join(',')
    expect(selectors).toContain('.exp-table td:nth-child(3)')
    expect(selectors).toContain('.exp-table td:nth-child(5)')
  })
  it('gives the budget period tile a row of its own', () => {
    expect(decl('budget.css', MEDIUM, '.bud-strip > div:first-child')).toMatch(/grid-column:\s*1 \/ -1/)
  })
  it('draws no card outline around the budget tiles, which shows between them in the dark theme', () => {
    const strip = rules(sheet('budget.css')).find((r) => r.selector === '.card.bud-strip' && r.within.length === 0)!
    expect(strip.body).toMatch(/box-shadow:\s*none/)
  })
  it('lays the investment tiles out in three columns and the two cards at the foot one under the other', () => {
    expect(decl('investments.css', MEDIUM, '.inv-cards')).toMatch(/grid-template-columns:\s*repeat\(3/)
    expect(decl('investments.css', MEDIUM, '.inv-cards > .card:first-child')).toMatch(/grid-column:\s*span 2/)
    expect(decl('investments.css', MEDIUM, '.inv-grid')).toMatch(/grid-template-columns:\s*minmax\(0, 1fr\)/)
  })
  it('below 960 px lays the four report tiles out two by two', () => {
    expect(decl('reports.css', NARROW, '.rep-cards')).toMatch(/grid-template-columns:\s*repeat\(2, minmax\(0, 1fr\)\)/)
  })
  it('below 960 px puts the net worth split under the figure and drops the tiles\' small charts', () => {
    expect(decl('overview.css', NARROW, '.nw-hd')).toMatch(/flex-wrap:\s*wrap/)
    expect(decl('overview.css', NARROW, '.mtile .spark')).toMatch(/display:\s*none/)
  })
})
