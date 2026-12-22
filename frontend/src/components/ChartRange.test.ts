import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { axisLabels, chartChange, chartWindow, useChartRange } from './ChartRange'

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
  it('holds 36 months in the last 3 years, or the whole of a shorter history (issue #271)', () => {
    expect(chartWindow('m36', now, '2020-03-15')).toEqual({ from: '2023-12-01', to: now, axisTo: now })
    expect(chartWindow('m36', now).from).toBe('2023-12-01')
    expect(chartWindow('m36', now, '2025-03-15').from).toBe('2025-03-15')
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
  it('tells the year of every label when the axis is longer than one (issue #271)', () => {
    expect(axisLabels('2023-12-01', '2026-11-30')).toEqual(['dic 2023', 'set 2024', 'giu 2025', 'mar 2026', 'nov 2026'])
  })
})

describe('chartChange', () => {
  const now = '2026-11-30'
  const first = '2024-03-15'
  it('compares the current year with the end of the previous one, up to today', () => {
    expect(chartChange('y2026', now, first)).toEqual({ at: '2026-11-30', past: false, base: '2025-12-31', label: 'rispetto a fine 2025' })
  })
  it('gives a past year at its end, against the end of the year before', () => {
    expect(chartChange('y2025', now, first)).toEqual({ at: '2025-12-31', past: true, base: '2024-12-31', label: 'rispetto a fine 2024' })
  })
  it('compares a rolling window with the day before it starts', () => {
    expect(chartChange('d30', now, first)).toMatchObject({ at: now, past: false, base: '2026-10-31', label: 'rispetto a 30 giorni fa' })
    expect(chartChange('m6', now, first)).toMatchObject({ base: '2026-05-29', label: 'rispetto a 6 mesi fa' })
    expect(chartChange('m12', now, first)).toMatchObject({ base: '2025-11-30', label: 'rispetto a fine novembre 2025' })
    expect(chartChange('m36', now, '2020-03-15')).toMatchObject({ base: '2023-11-30', label: 'rispetto a fine novembre 2023' })
  })
  it('shows no change when the window starts before the first opening', () => {
    expect(chartChange('y2024', now, first).base).toBeNull()
    expect(chartChange('m12', now, '2026-01-01').base).toBeNull()
    expect(chartChange('all', now, first).base).toBeNull()
    expect(chartChange('m36', now, first).base).toBeNull()
  })
})

describe('a chart range of its own (issue #174)', () => {
  afterEach(() => localStorage.clear())
  it('remembers the Patrimonio chart apart from the overview', () => {
    const now = '2026-12-02'
    const reports = renderHook(() => useChartRange(now, 'reports'))
    act(() => reports.result.current[1]('m6'))
    expect(renderHook(() => useChartRange(now, 'reports')).result.current[0]).toBe('m6')
    expect(renderHook(() => useChartRange(now)).result.current[0]).toBe('y2026')
  })
})
