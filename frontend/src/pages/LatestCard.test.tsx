import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Transaction } from '../api/types'
import { ui } from '../i18n'
import { formatCents } from '../lib/money'
import { LatestCard } from './OverviewPage'
import { PanelProvider } from './panels'

vi.mock('../api/queries', async (orig) => ({
  ...(await orig<typeof import('../api/queries')>()),
  useAccounts: () => ({ data: [] }),
  useCategories: () => ({ data: [] }),
}))

const tx = (id: string, date: string, amount: number, extra: Partial<Transaction> = {}) =>
  ({ id, date, amount, description: id, merchant_name: null, category_id: null, account_id: 'cc', transfer_id: null, transfer: null, leg: null,
    split_id: null, split: null, cashback_of: null, draft: false, ...extra }) as unknown as Transaction

/** The server's pages, newest first, `limit` at a time. */
function serve(all: Transaction[]) {
  vi.stubGlobal('fetch', async (url: string) => {
    const q = new URL(url, 'http://x').searchParams
    const limit = Number(q.get('limit'))
    const from = q.get('cursor') ? Number(q.get('cursor')) : 0
    const items = all.slice(from, from + limit)
    const next = from + limit < all.length ? String(from + limit) : null
    return new Response(JSON.stringify({ items, next_cursor: next, totals: { count: all.length, income: 0, expenses: 0 } }), { status: 200 })
  })
}

const card = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <PanelProvider>
          <LatestCard />
        </PanelProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )

afterEach(() => vi.unstubAllGlobals())

describe('LatestCard (issue #204)', () => {
  it('shows the expenses when the newest movements are all late cashbacks', async () => {
    const days = ['2026-11-06', '2026-11-05', '2026-11-04', '2026-11-03', '2026-11-02', '2026-11-01']
    // More than one page of them: their expenses go back further than that.
    const cashbacks = Array.from({ length: 40 }, (_, i) => tx(`cb${i}`, '2026-11-27', 50, { cashback_of: `e${i}` }))
    const expenses = days.map((d, i) => tx(`Supermercato ${i}`, d, -5000, { id: `e${i}` } as Partial<Transaction>))
    serve([...cashbacks, ...expenses])
    card()
    await waitFor(() => expect(screen.getAllByRole('button', { name: /Supermercato/ })).toHaveLength(6))
  })

  it('draws a split payment once, as its parts (issue #216)', async () => {
    // 60,00 at Supermercato split in 40,00 and 20,00.
    const split = { amount: -6000, part_ids: ['p1', 'p2'], parts: [], merchant_name: 'Supermercato', description: null } as unknown as Transaction['split']
    serve([
      tx('p2', '2026-11-06', -2000, { merchant_name: 'Supermercato', split_id: 's', split }),
      tx('p1', '2026-11-06', -4000, { merchant_name: 'Supermercato', split_id: 's', split }),
    ])
    const { container } = card()
    await waitFor(() => expect(screen.getAllByRole('button', { name: /Supermercato/ })).toHaveLength(2))
    expect(container.querySelector('.day-hd .num')?.textContent).toBe(formatCents(-6000))
  })

  it('says there is nothing yet only when there is nothing', async () => {
    serve([])
    card()
    expect(await screen.findByText(ui.overview.nothingYet)).toBeTruthy()
  })
})
