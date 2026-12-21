import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ConfirmProvider } from '../components/Confirm'
import { ui } from '../i18n'
import { PanelProvider } from './panels'
import { RecurringPage } from './RecurringPage'

const conto = { id: 'cc', name: 'Conto corrente', kind: 'cash', subtype: 'current', color: '#2563eb', icon: 'landmark', archived: false }
const vecchio = { ...conto, id: 'cv', name: 'Conto vecchio', archived: true }
const rent = {
  id: 's1', kind: 'transaction', account_id: 'cc', to_account_id: null, amount: -50000, fee: 0, fee_account_id: null, fee_cost_account_id: null,
  description: 'Affitto', category_id: null, merchant_id: null, note: '', every_n: 1, unit: 'month', anchor_date: '2026-11-30',
  start_date: '2026-11-30', end_date: null, weekend_shift: 'none', active: true, auto_post: true, next_due: '2026-12-30', pending: [],
}

/** The API with these answers by path; the bodies it was sent are kept. */
function serve(answers: Record<string, unknown>) {
  const sent: { method: string; path: string; body: unknown }[] = []
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    const path = new URL(url, 'http://x').pathname.replace('/api/v1', '')
    if (init?.method && init.method !== 'GET') sent.push({ method: init.method, path, body: init.body ? JSON.parse(String(init.body)) : null })
    return new Response(JSON.stringify(answers[path] ?? { items: [] }), { status: 200 })
  })
  return sent
}

const page = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <PanelProvider>
          <ConfirmProvider>
            <RecurringPage />
          </ConfirmProvider>
        </PanelProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )

afterEach(() => vi.unstubAllGlobals())

describe('RecurringPage', () => {
  it('says a series is stopped by its archived account (issue #244)', async () => {
    serve({ '/accounts': { items: [conto, vecchio] }, '/recurring': { items: [rent, { ...rent, id: 's2', description: 'Palestra', account_id: 'cv', next_due: null }] } })
    page()
    const row = (await screen.findByText('Palestra')).closest('tr')!
    expect(await screen.findByText(ui.recurring.accountArchived)).toBeTruthy()
    expect(row.textContent).toContain(ui.recurring.accountArchived)
    expect(row.textContent).not.toContain(ui.recurring.automatic)
    expect(screen.getByText('Affitto').closest('tr')!.textContent).toContain(ui.recurring.automatic)
    // One of the two still posts by itself.
    expect(screen.getByText(ui.recurring.counts(2, 1))).toBeTruthy()
  })
})
