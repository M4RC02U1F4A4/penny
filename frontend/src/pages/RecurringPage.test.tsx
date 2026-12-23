import { QueryClient } from '@tanstack/react-query'
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { today } from '../lib/dates'
import { Around, conto, serve } from '../test/app'
import { RecurringPage } from './RecurringPage'

const rent = {
  id: 's1', kind: 'transaction', account_id: 'cc', to_account_id: null, amount: -50000, fee: 0, fee_account_id: null, fee_cost_account_id: null,
  description: 'Affitto', category_id: null, merchant_id: null, note: '', every_n: 1, unit: 'month', anchor_date: '2026-11-30',
  start_date: '2026-11-30', end_date: null, weekend_shift: 'none', active: true, auto_post: true, next_due: '2026-12-30', pending: [] as unknown[],
}
const waiting = { id: 'o1', series_id: 's1', due_date: '2026-11-30', date: '2026-11-30', state: 'pending', transaction_id: null, transfer_id: null, amount: null }

const page = (client?: QueryClient) => render(<Around client={client}><RecurringPage /></Around>)

afterEach(() => vi.unstubAllGlobals())

describe('RecurringPage', () => {
  it('says a series is stopped by its archived account (issue #244)', async () => {
    serve({ '/accounts': { items: [conto, { ...conto, id: 'cv', name: 'Conto vecchio', archived: true }] },
      '/recurring': { items: [rent, { ...rent, id: 's2', description: 'Palestra', account_id: 'cv', next_due: null }] } })
    page()
    const row = (await screen.findByText('Palestra')).closest('tr')!
    expect(await screen.findByText(ui.recurring.accountArchived)).toBeTruthy()
    expect(row.textContent).toContain(ui.recurring.accountArchived)
    expect(row.textContent).not.toContain(ui.recurring.automatic)
    expect(screen.getByText('Affitto').closest('tr')!.textContent).toContain(ui.recurring.automatic)
    // One of the two still posts by itself.
    expect(screen.getByText(ui.recurring.counts(2, 1))).toBeTruthy()
  })

  it('confirms the amount the series has now, until it is typed over (issue #254)', async () => {
    let amount = -50000
    const sent = serve({ '/accounts': { items: [conto] }, '/recurring': () => ({ items: [{ ...rent, amount, pending: [waiting] }] }) })
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    page(client)
    const field = await screen.findByLabelText<HTMLInputElement>(ui.form.amount)
    amount = -52000
    await act(() => client.invalidateQueries({ queryKey: ['recurring'] }))
    await waitFor(() => expect(field.value).toContain('520'))
    await userEvent.click(screen.getByRole('button', { name: ui.recurring.confirm }))
    await waitFor(() => expect(sent[0]).toMatchObject({ path: '/occurrences/o1/confirm', body: { amount: -52000, date: '2026-11-30' } }))
    await userEvent.clear(field)
    await userEvent.type(field, '-510')
    amount = -53000
    await act(() => client.invalidateQueries({ queryKey: ['recurring'] }))
    expect(field.value).toBe('-510')
  })

  it('keeps the sign of the series on a confirmed amount (issue #253)', async () => {
    const sent = serve({ '/accounts': { items: [conto] }, '/recurring': { items: [{ ...rent, pending: [waiting] }] } })
    page()
    const field = await screen.findByLabelText<HTMLInputElement>(ui.form.amount)
    await userEvent.clear(field)
    await userEvent.type(field, '510')
    await userEvent.click(screen.getByRole('button', { name: ui.recurring.confirm }))
    await waitFor(() => expect(sent[0]).toMatchObject({ body: { amount: -51000 } }))
  })

  it('lists what each past date posted, not the amount of today (issue #254)', async () => {
    serve({ '/accounts': { items: [conto] }, '/recurring': { items: [rent] },
      '/recurring/s1/occurrences': { items: [{ ...waiting, state: 'posted', transaction_id: 't1', amount: -45000 }, { ...waiting, id: 'o2', due_date: '2026-10-30', date: '2026-10-30', state: 'posted' }] } })
    page()
    await userEvent.click(await screen.findByText('Affitto'))
    const past = (await screen.findByText(ui.recurring.past)).closest<HTMLElement>('.field')!
    await waitFor(() => expect(past.textContent).toContain('450,00'))
    expect(past.textContent).not.toContain('500,00')
    // The other one's movement was deleted: posted, without an amount.
    expect(within(past).getAllByText(new RegExp(ui.recurring.posted))).toHaveLength(2)
  })

  it('posts the next due date on the day it arrived early (issue #273)', async () => {
    const soon = new Date(Date.now() + 4 * 86400000).toISOString().slice(0, 10)
    const sent = serve({ '/accounts': { items: [conto] }, '/recurring': { items: [{ ...rent, next_due: soon }] },
      '/recurring/s1/occurrences': { items: [{ ...waiting, id: null, due_date: soon, date: soon, state: 'upcoming' }] } })
    page()
    await userEvent.click(await screen.findByText('Affitto'))
    await userEvent.click(await screen.findByRole('button', { name: ui.recurring.arrived }))
    const field = screen.getByLabelText<HTMLInputElement>(ui.form.amount)
    expect(field.value).toContain('500')
    await userEvent.clear(field)
    // Enter posts it, and does not save the series.
    await userEvent.type(field, '510{Enter}')
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0]).toMatchObject({ path: '/recurring/s1/occurrences', body: { due_date: soon, date: today(), amount: -51000 } })
  })

  it('offers no early posting on a paused series (issue #273)', async () => {
    serve({ '/accounts': { items: [conto] }, '/recurring': { items: [{ ...rent, active: false, next_due: null }] },
      '/recurring/s1/occurrences': { items: [waiting, { ...waiting, id: null, due_date: '2099-12-30', date: '2099-12-30', state: 'upcoming' }] } })
    page()
    await userEvent.click(await screen.findByText('Affitto'))
    await screen.findByText(ui.recurring.past)
    expect(screen.queryByRole('button', { name: ui.recurring.arrived })).toBeNull()
  })

  it('takes the sign of a new series from its kind, an expense at first (issue #253)', async () => {
    const sent = serve({ '/accounts': { items: [conto] } })
    page()
    await userEvent.click((await screen.findAllByRole('button', { name: ui.recurring.new }))[0]!)
    await screen.findByRole('option', { name: 'Conto corrente' })
    await userEvent.selectOptions(screen.getByLabelText(ui.form.account), 'cc')
    expect(screen.getByRole('button', { name: ui.form.expense }).getAttribute('aria-pressed')).toBe('true')
    await userEvent.type(screen.getByLabelText(ui.recurring.expectedAmount), '500')
    await userEvent.click(screen.getByRole('button', { name: ui.actions.save }))
    await waitFor(() => expect(sent[0]).toMatchObject({ path: '/recurring', body: { kind: 'transaction', amount: -50000 } }))
  })

  it.each([[-50000, 50000], [120000, -120000]])('opens a series of %i on its kind and turns it into %i (issue #253)', async (amount, other) => {
    const sent = serve({ '/accounts': { items: [conto] }, '/recurring': { items: [{ ...rent, amount }] } })
    page()
    await userEvent.click(await screen.findByText('Affitto'))
    const field = await screen.findByLabelText<HTMLInputElement>(ui.recurring.expectedAmount)
    expect(field.value).not.toMatch(/[-+−]/)
    const [now, next] = amount < 0 ? [ui.form.expense, ui.form.income] : [ui.form.income, ui.form.expense]
    expect(screen.getByRole('button', { name: now }).getAttribute('aria-pressed')).toBe('true')
    await userEvent.click(screen.getByRole('button', { name: next }))
    await userEvent.click(screen.getByRole('button', { name: ui.actions.save }))
    await waitFor(() => expect(sent[0]).toMatchObject({ path: '/recurring/s1', body: { kind: 'transaction', amount: other } }))
  })
})
