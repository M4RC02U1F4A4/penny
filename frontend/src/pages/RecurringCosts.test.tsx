import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { Series } from '../api/types'
import { ui } from '../i18n'
import { formatCents } from '../lib/money'
import { RecurringCostsCard } from './RecurringCosts'

vi.mock('../api/client', () => ({
  get: () => Promise.resolve({ items: [{ series_id: 'palestra', occurrences: 12, total: -12000, fees: 0 }] }),
}))

const palestra = { id: 'palestra', kind: 'transaction', amount: -1000, account_id: 'corrente', category_id: null, to_account_id: null, description: 'Palestra' } as unknown as Series

/** The words of the line under the total that the private blur leaves
 * readable: everything but its amount elements (issue #193). */
const readable = (line: Element) => {
  const copy = line.cloneNode(true) as Element
  copy.querySelectorAll('.num').forEach((n) => n.remove())
  return copy.textContent ?? ''
}

describe('RecurringCostsCard with hidden amounts', () => {
  it('puts the average under the total in an amount element, so the blur covers it', async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <RecurringCostsCard series={[palestra]} accounts={[]} categories={[]} onOpen={() => {}} />
      </QueryClientProvider>,
    )
    const line = (await screen.findByText(ui.recurring.costs.active(1), { exact: false })).closest('.small-l')!
    expect(line.querySelector('.num')?.textContent).toBe(formatCents(1000, { currency: true }))
    expect(readable(line)).not.toContain(formatCents(1000))
    expect(readable(line)).toContain(ui.recurring.costs.active(1))

    await userEvent.click(screen.getByRole('button', { name: ui.recurring.costs.perMonth }))
    expect(line.querySelector('.num')?.textContent).toBe(formatCents(12000, { currency: true }))
    expect(readable(line)).not.toContain(formatCents(12000))
  })
})
