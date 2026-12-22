// @vitest-environment jsdom
import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { MonthSummary } from '../../api/types'
import { MonthlyChart } from './MonthlyTab'

const months = Array.from({ length: 12 }, (_, i) => ({
  start: `2026-${String(i + 1).padStart(2, '0')}-01`,
  summary: { income: 200000, expenses: i === 11 ? 1500000 : 100000, invested: 0, investment_fees: 0, put_aside: 0, left_over: i === 11 ? -1300000 : 100000 },
})) as unknown as MonthSummary[]

const draw = (phone: boolean) => {
  vi.stubGlobal('matchMedia', () => ({ matches: phone, addEventListener: () => {}, removeEventListener: () => {} }))
  const { container } = render(<MonthlyChart months={months} />)
  return {
    width: Number(container.querySelector('svg')!.getAttribute('viewBox')!.split(' ')[2]),
    ticks: [...container.querySelectorAll('.axis')].map((t) => ({ text: t.textContent!, x: Number(t.getAttribute('x')) })),
    months: [...container.querySelectorAll('.axis-x')].map((t) => t.textContent),
  }
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('is drawn at the width of a phone, so its text is not scaled down (issue #269)', () => {
  const c = draw(true)
  expect(c.width).toBeLessThanOrEqual(360)
  expect(c.months).toHaveLength(12)
  expect(c.months.every((m) => m!.length === 1)).toBe(true)
  expect(c.ticks.some((t) => t.text.endsWith('k'))).toBe(true)
})

it('leaves the longest amount of the axis its room on a computer', () => {
  const c = draw(false)
  expect(c.width).toBe(1000)
  for (const t of c.ticks) expect(t.x).toBeGreaterThanOrEqual(t.text.length * 6)
})
