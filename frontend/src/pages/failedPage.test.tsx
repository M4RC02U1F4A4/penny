import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, renderHook, screen, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useCapitalFlows } from '../api/queries'
import type { Account } from '../api/types'
import { ui } from '../i18n'
import { LatestCard } from './OverviewPage'
import { PanelProvider } from './panels'
import { SpotCheck } from './SpotCheck'
import { TransactionsPage } from './TransactionsPage'
import { PeriodProvider } from '../components/period'

// Issue #248: a next page that fails is asked once, not without end.

const tx = (i: number) => ({ id: `t${i}`, date: '2026-12-01', amount: 100, description: `Rimborso ${i}`, merchant_name: null, category_id: null, account_id: 'cc', kind: 'income',
  transfer_id: null, transfer: null, leg: null, split_id: null, split: null, cashback_of: 'e', draft: false, owed: [] })

let asked = 0
beforeEach(() => {
  asked = 0
  vi.stubGlobal('fetch', async (url: string) => {
    const u = new URL(url, 'http://x')
    if (!u.pathname.endsWith('/transactions')) return new Response(JSON.stringify({ items: [] }), { status: 200 })
    if (!u.searchParams.get('cursor')) return new Response(JSON.stringify({ items: [tx(1), tx(2)], next_cursor: 'c2', totals: { count: 500, income: 0, expenses: 0 } }), { status: 200 })
    asked++
    await new Promise((r) => setTimeout(r, 5))
    return new Response('{"code":"internal"}', { status: 500 })
  })
  // The end of a list is always in view.
  vi.stubGlobal('IntersectionObserver', class {
    cb: (e: { isIntersecting: boolean }[]) => void
    constructor(cb: (e: { isIntersecting: boolean }[]) => void) { this.cb = cb }
    observe() { setTimeout(() => this.cb([{ isIntersecting: true }]), 0) }
    disconnect() {}
  })
})
afterEach(() => vi.unstubAllGlobals())

const Around = ({ children }: { children: ReactNode }) => (
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <MemoryRouter>
      <PeriodProvider>
        <PanelProvider>{children}</PanelProvider>
      </PeriodProvider>
    </MemoryRouter>
  </QueryClientProvider>
)
const settled = async () => {
  await waitFor(() => expect(asked).toBeGreaterThan(0))
  await act(() => new Promise((r) => setTimeout(r, 200)))
}
const account = { id: 'cc', name: 'Conto corrente', kind: 'cash', archived: false } as unknown as Account

describe('a next page that fails', () => {
  it('is not asked again by Movimenti, which keeps its button', async () => {
    render(<Around><TransactionsPage /></Around>)
    await settled()
    expect(asked).toBe(1)
    expect(screen.getByText(ui.actions.loadMore)).toBeTruthy()
  })
  it('is not asked again by the latest movements', async () => {
    render(<Around><LatestCard /></Around>)
    await settled()
    expect(asked).toBe(1)
  })
  it('is not asked again by the statement check, which says so', async () => {
    render(<Around><SpotCheck account={account} accounts={[account]} categories={[]} onDone={() => {}} /></Around>)
    await settled()
    expect(asked).toBe(1)
    expect(screen.getByRole('alert')).toBeTruthy()
  })
  it('is not asked again for the capital flows', async () => {
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    const { result } = renderHook(() => useCapitalFlows('cc', undefined, undefined, true), { wrapper: ({ children }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider> })
    await settled()
    expect(asked).toBe(1)
    expect(result.current).toBeNull()
  })
})
