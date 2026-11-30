import { describe, expect, it } from 'vitest'
import { axisLabels, chartWindow } from './ChartRange'

describe('chartWindow', () => {
  const now = '2026-11-30'
  it('draws the current year on a January–December axis, data up to today', () => {
    expect(chartWindow('y2026', now)).toEqual({ from: '2026-01-01', to: '2026-11-30', axisTo: '2026-12-31' })
  })
  it('gives a past year in full', () => {
    expect(chartWindow('y2025', now)).toEqual({ from: '2025-01-01', to: '2025-12-31', axisTo: '2025-12-31' })
  })
  it('keeps the rolling windows', () => {
    expect(chartWindow('d30', now).from).toBe('2026-11-01')
    expect(chartWindow('m12', now).from).toBe('2025-12-01')
    expect(chartWindow('all', now, '2024-03-15').from).toBe('2024-03-15')
  })
})

describe('axisLabels', () => {
  it('uses months for a year and days for a month', () => {
    expect(axisLabels('2026-01-01', '2026-12-31')).toEqual(['gen 2026', 'apr', 'lug', 'ott', 'dic 2026'])
    expect(axisLabels('2026-11-01', '2026-11-30')[0]).toBe('1 nov')
  })
  it('names the month that starts nearest to each quarter of the axis', () => {
    // 75% of 2026 is 1 October: October, not September
    expect(axisLabels('2026-01-01', '2026-12-31')[3]).toBe('ott')
    // twelve months from December: quarters fall on 1 Mar, 31 May, 30 Aug
    expect(axisLabels('2025-12-01', '2026-11-30')).toEqual(['dic 2025', 'mar', 'giu', 'set', 'nov 2026'])
  })
})
