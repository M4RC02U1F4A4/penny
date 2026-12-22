import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { MemoryRouter } from 'react-router'
import { vi } from 'vitest'
import { ConfirmProvider } from '../components/Confirm'
import { PeriodProvider } from '../components/period'
import { PanelProvider } from '../pages/panels'

export interface Sent {
  method: string
  path: string
  body: unknown
}

/** Stands for the server: answers by path (an empty list for the others; a
 * function is called at each request with its query, a number is a refusal
 * with that status) after a moment, as a real one, and gives back the writes it
 * receives. */
export function serve(answers: Record<string, unknown>): Sent[] {
  const sent: Sent[] = []
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    const { pathname, searchParams } = new URL(url, 'http://x')
    const path = pathname.replace('/api/v1', '')
    const method = init?.method ?? 'GET'
    if (method !== 'GET') sent.push({ method, path, body: init?.body ? JSON.parse(String(init.body)) : null })
    await new Promise((r) => setTimeout(r, 10))
    const held = answers[`${method} ${path}`] ?? answers[path]
    const answer = typeof held === 'function' ? await (held as (q: URLSearchParams) => unknown)(searchParams) : held
    if (typeof answer === 'number') return new Response(JSON.stringify({ code: answer === 404 ? 'not_found' : 'internal' }), { status: answer })
    return new Response(JSON.stringify(answer ?? { items: [], next_cursor: null, totals: { count: 0, income: 0, expenses: 0 } }), { status: 200 })
  })
  return sent
}

/** What the app puts around its pages. */
export function Around({ children, at = '/', client }: { children: ReactNode; at?: string; client?: QueryClient }) {
  return (
    <QueryClientProvider client={client ?? new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[at]}>
        <PeriodProvider>
          <PanelProvider>
            <ConfirmProvider>{children}</ConfirmProvider>
          </PanelProvider>
        </PeriodProvider>
      </MemoryRouter>
    </QueryClientProvider>
  )
}

export const conto = {
  id: 'cc', name: 'Conto corrente', kind: 'cash', subtype: 'current', color: '#1570ef', icon: 'landmark', archived: false,
  opening_date: '2026-01-01', opening_balance: 0, sort_order: 0, balance: 0,
}
export const fondo = { ...conto, id: 'fo', name: 'Fondo nuovo', kind: 'investment', subtype: 'brokerage', icon: 'trending-up' }
