import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { MonthSummary, Point } from '../../api/types'
import { MonthlyChart } from '../../pages/reports/MonthlyTab'
import { NetWorthChart } from '../../pages/reports/NetWorthTab'
import { BarChart } from './BarChart'

// The guide lines each chart draws today, as [y, label]: sharing the tick
// helper (issue #221) must not move one pixel.
const guides = (container: HTMLElement) =>
  [...container.querySelectorAll('svg > g > line')].map((l) => [Number(l.getAttribute('y1')), l.parentElement!.querySelector('text')!.textContent])

const bars = (...values: number[]) => values.map((value, i) => ({ label: String(2020 + i), value }))
const zero = { income: 0, expenses: 0, invested: 0, investment_fees: 0, put_aside: 0, left_over: 0, put_aside_bp: null, left_over_bp: null }
const months = (...rows: [number, number, number, number][]): MonthSummary[] =>
  rows.map(([income, expenses, invested, left_over], i) => ({ start: `2026-${String(i + 1).padStart(2, '0')}-01`, summary: { ...zero, income, expenses, invested, left_over } }))
const points = (...rows: [number, number][]): Point[] =>
  rows.map(([value, cash], i) => ({ date: `2026-${String(i + 1).padStart(2, '0')}-01`, value, cash }) as Point)

const CASES = {
  bar: [bars(120000, -45000, 300000), bars(0, 0), bars(-5000, -20000), bars(7), bars(2), bars(1500000, 980000)],
  monthly: [months([250000, 180000, 30000, 40000], [260000, 300000, 0, -40000]), months([0, 0, 0, 0]), months([90000, 40000, 20000, 30000]), months([7, 3, 0, 4])],
  netWorth: [points([4000000, 1500000], [4424399, 1600000]), points([-150000, -150000], [1, 1]), points([0, 0]), points([25000, 25000], [32000, 20000], [41000, 18000])],
}

describe('chart axes', () => {
  it('BarChart', () => {
    expect(CASES.bar.map((b) => guides(render(<BarChart bars={b} />).container))).toEqual(EXPECTED.bar)
  })
  it('MonthlyChart', () => {
    expect(CASES.monthly.map((m) => guides(render(<MonthlyChart months={m} />).container))).toEqual(EXPECTED.monthly)
  })
  it('NetWorthChart', () => {
    expect(CASES.netWorth.map((p) => guides(render(<NetWorthChart points={p} />).container))).toEqual(EXPECTED.netWorth)
  })
})

const EXPECTED: Record<'bar' | 'monthly' | 'netWorth', [number, string][][]> = {
  bar: [
    [[180, '−2.000'], [128, '0'], [76, '2.000'], [24, '4.000']],
    [[180, '0'], [24, '0,01'], [-132, '0,02']],
    [[180, '−200'], [128, '−100'], [76, '0'], [24, '100']],
    [[180, '0'], [128, '0,02'], [76, '0,05'], [24, '0,07']],
    [[180, '0'], [102, '0,01'], [24, '0,02'], [-54, '0,03']],
    [[180, '0'], [128, '5.000'], [76, '10.000'], [24, '15.000']],
  ],
  monthly: [
    [[196, '−1.000'], [149.5, '0'], [103, '1.000'], [56.5, '2.000'], [10, '3.000']],
    [[196, '0'], [10, '0,01']],
    [[196, '0'], [158.8, '200'], [121.6, '400'], [84.4, '600'], [47.2, '800'], [10, '1.000']],
    [[196, '0'], [149.5, '0,02'], [103, '0,04'], [56.5, '0,06'], [10, '0,08']],
  ],
  netWorth: [
    [[208, '0'], [141.33333333333331, '20k'], [74.66666666666666, '40k'], [8, '60k']],
    [[208, '−1,5k'], [158, '−1k'], [108, '−0,5k'], [58, '0'], [8, '0,5k']],
    [[208, '0'], [8, '0k']],
    [[208, '0'], [141.33333333333331, '0,2k'], [74.66666666666666, '0,4k'], [8, '0,6k']],
  ],
}
