import { render } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { chartWindow } from '../../components/ChartRange'
import { today } from '../../lib/dates'
import { csvName } from '../ReportsPage'
import { NetWorthTab } from './NetWorthTab'

vi.mock('../../api/queries', async (orig) => ({
  ...(await orig<typeof import('../../api/queries')>()),
  useAccounts: () => ({ data: [] }),
  useFirstOpening: () => undefined,
  useNetWorthFull: () => ({ data: { items: [{ date: '2026-01-01', value: 100000, cash: 100000, investment: 0 }], accounts: [] } }),
}))

describe('the net worth CSV (issue #220)', () => {
  it('is named with the chart’s window, not the page’s period', () => {
    localStorage.setItem('penny-chart-range-reports', 'm6')
    const onCSV = vi.fn()
    render(<NetWorthTab onCSV={onCSV} />)
    const now = today()
    const win = chartWindow('m6', now)
    const [, window] = onCSV.mock.calls.find(([f]) => f)!
    expect(window).toEqual({ from: win.from, to: win.to })
    expect(csvName('networth', window)).toBe(`penny-networth-${win.from}-${win.to}.csv`)
  })
})
