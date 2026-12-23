// @vitest-environment jsdom
import { cleanup, render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { YearsReview } from '../../api/types'
import { today } from '../../lib/dates'
import { Around, conto, serve } from '../../test/app'
import { ReportsPage } from '../ReportsPage'

const now = Number(today().slice(0, 4))
const review = (from: number, to: number): YearsReview => {
  const years = Array.from({ length: to - from + 1 }, (_, i) => ({
    year: from + i, from: `${from + i}-01-01`, to: `${from + i}-12-31`, partial: from + i === now, net_worth: 100000 * (i + 1), investments: null,
    summary: { income: 300000, expenses: 200000, put_aside: 100000, invested: 0, investment_fees: 0, left_over: 100000, put_aside_bp: 3333, left_over_bp: 3333 },
  }))
  return {
    from: `${from}-01-01`, to: today(), partial: true, compare: to - from > 1 ? { from, to: to - 1 } : null, years,
    summary: { ...years[0]!.summary, put_aside: 100000 * years.length },
    net_worth: { start: 0, end: 100000 * years.length, opening: 0, gain: 0, fees: 0 },
    categories: [{ category_id: 'casa', spent: years.map(() => 200000), total: 200000 * years.length }],
  }
}

const asked: string[] = []
beforeEach(() => {
  asked.length = 0
  localStorage.clear()
  vi.stubGlobal('scrollTo', () => {})
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} }))
  serve({
    '/accounts': { items: [{ ...conto, opening_date: `${now - 7}-01-01` }] },
    '/categories': { items: [{ id: 'casa', name: 'Casa', color: '#1570ef', icon: 'house', parent_id: null, system_key: null }] },
    // Anno is only opened here, not drawn: its report never comes.
    '/reports/year': () => new Promise(() => {}),
    '/reports/years': (q: URLSearchParams) => {
      asked.push(`${q.get('from')}-${q.get('to')}`)
      return review(Number(q.get('from')), Number(q.get('to')))
    },
  })
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it('starts from 5 years, follows the choice and remembers it', async () => {
  render(<ReportsPage />, { wrapper: ({ children }) => <Around at="/resoconti?tab=years">{children}</Around> })
  await screen.findByRole('table')
  expect(asked).toEqual([`${now - 4}-${now}`])
  await userEvent.click(screen.getByRole('button', { name: '3 anni' }))
  await vi.waitFor(() => expect(asked).toContain(`${now - 2}-${now}`))
  expect(localStorage.getItem('penny-years')).toBe('3')
  expect(screen.queryByRole('button', { name: '10 anni' })).toBeNull()
})

it('a cell opens the movements of its category and year, a year opens Anno', async () => {
  render(<ReportsPage />, { wrapper: ({ children }) => <Around at="/resoconti?tab=years">{children}</Around> })
  const table = await screen.findByRole('table')
  const cells = within(table).getAllByRole('link')
  expect(cells).toHaveLength(5)
  expect(cells[1]!.getAttribute('href')).toBe(`/movimenti?category=casa&from=${now - 3}-01-01&to=${now - 3}-12-31`)
  await userEvent.click(within(table).getByRole('button', { name: String(now - 3) }))
  expect(screen.getByRole('tab', { name: 'Anno' }).getAttribute('aria-selected')).toBe('true')
})

it('centres the expenses in a low column and leaves them out where they do not fit (issue #274)', async () => {
  serve({
    '/accounts': { items: [{ ...conto, opening_date: `${now - 7}-01-01` }] },
    '/categories': { items: [] },
    '/reports/years': (q: URLSearchParams) => {
      const y = review(Number(q.get('from')), Number(q.get('to')))
      ;[2000000, 200000, 100000].forEach((expenses, i) => {
        y.years[i]!.summary = { ...y.years[i]!.summary, income: 3000000, expenses, put_aside: 3000000 - expenses }
      })
      return y
    },
  })
  const { container } = render(<ReportsPage />, { wrapper: ({ children }) => <Around at="/resoconti?tab=years">{children}</Around> })
  await screen.findByRole('table')
  // Of 230px: 153, 15 and 8.
  const [high, low, least] = container.querySelectorAll('.ys-col i.exp')
  expect([high!.textContent, high!.classList.contains('low')]).toEqual(['20.000', false])
  expect([low!.textContent, low!.classList.contains('low')]).toEqual(['2.000', true])
  expect(least!.textContent).toBe('')
})
