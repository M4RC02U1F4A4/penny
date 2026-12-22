import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Link, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Transaction } from '../api/types'
import { ui } from '../i18n'
import { addDays, formatDayMonth, today } from '../lib/dates'
import { formatCents } from '../lib/money'
import { Around, conto, fondo, serve } from '../test/app'
import { AccountPage } from './AccountPage'

afterEach(() => vi.unstubAllGlobals())

const now = today()
const year = Number(now.slice(0, 4))
const tx = (id: string, date: string, amount: number, extra: Partial<Transaction> = {}) =>
  ({ id, date, amount, description: id, merchant_name: null, category_id: null, account_id: 'fo', transfer_id: null, transfer: null, leg: null,
    split_id: null, split: null, cashback_of: null, capital_flow: true, draft: false, ...extra }) as unknown as Transaction

/** An account with its movements, newest first, nine a page. */
function open(account: typeof conto, all: Transaction[], valued = addDays(now, -10)) {
  serve({
    '/accounts': { items: [{ ...account, last_valuation_date: valued }, { ...fondo, id: 'altro', name: 'Altro fondo' }] },
    '/transactions': (q: URLSearchParams) => {
      const held = all.filter((t) => t.date >= (q.get('from') ?? '') && t.date <= (q.get('to') ?? '9999'))
      const at = Number(q.get('cursor') ?? 0)
      return { items: held.slice(at, at + 9), next_cursor: held.length > at + 9 ? String(at + 9) : null, totals: { count: held.length, income: 0, expenses: 0 } }
    },
  })
  render(<Around at={`/conti/${account.id}`}><Link to="/conti/altro">vai</Link><Routes><Route path="/conti/:id" element={<AccountPage />} /></Routes></Around>)
}

const cashbacks = (n: number) => Array.from({ length: n }, (_, i) => tx(`Cashback ${i}`, addDays(now, 20 - i), 110, { cashback_of: `e${i}` }))

describe('movements still to come on an investment (issue #270)', () => {
  it('leaves the list to the real ones and counts the others above it', async () => {
    // More of them than a page holds.
    open(fondo, [...cashbacks(12), tx('Versato oggi', now, 5000), tx('Versato prima', addDays(now, -3), 7000)])
    const line = await screen.findByRole('button', { name: new RegExp(ui.accountPage.toCome(12)) })
    expect(line.textContent).toContain(formatCents(12 * 110, { sign: true }))
    expect(line.textContent).toContain(ui.accountPage.toComeBy(formatDayMonth(addDays(now, 20), year)))
    expect(await screen.findByRole('button', { name: /Versato oggi/ })).toBeTruthy()
    expect(screen.getByRole('button', { name: /Versato prima/ })).toBeTruthy()
    expect(screen.queryAllByRole('button', { name: /Cashback \d/ })).toHaveLength(0)

    await userEvent.click(line)
    expect(line.getAttribute('aria-expanded')).toBe('true')
    expect(screen.getAllByRole('button', { name: /Cashback \d/ })).toHaveLength(12)
    await userEvent.click(line)
    expect(screen.queryAllByRole('button', { name: /Cashback \d/ })).toHaveLength(0)
  })

  it('starts closed on the next account too', async () => {
    open(fondo, cashbacks(2))
    await userEvent.click(await screen.findByRole('button', { name: new RegExp(ui.accountPage.toCome(2)) }))
    await userEvent.click(screen.getByText('vai'))
    await screen.findAllByText('Altro fondo')
    const line = await screen.findByRole('button', { name: new RegExp(ui.accountPage.toCome(2)) })
    expect(line.getAttribute('aria-expanded')).toBe('false')
  })

  it('is not there when nothing is to come', async () => {
    open(fondo, [tx('Versato oggi', now, 5000)])
    await screen.findByRole('button', { name: /Versato oggi/ })
    await new Promise((r) => setTimeout(r, 50))
    expect(document.querySelector('.to-come')).toBeNull()
  })

  it('does not count them in the value of today', async () => {
    open(fondo, [...cashbacks(1), tx('Versato prima', addDays(now, -20), 7000)])
    await screen.findByRole('button', { name: /Versato prima/ })
    expect(document.querySelector('.nw-delta')?.textContent).toContain(ui.accountPage.noMovesAfter)
  })

  it('leaves a cash account as it is', async () => {
    open(conto, [tx('Stipendio', addDays(now, 5), 100000, { account_id: 'cc', capital_flow: false })])
    await waitFor(() => expect(screen.getByRole('button', { name: /Stipendio/ })).toBeTruthy())
    expect(document.querySelector('.to-come')).toBeNull()
  })
})
