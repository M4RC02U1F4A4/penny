import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Transaction } from '../api/types'
import { modKey } from '../components/Shortcuts'
import { ui } from '../i18n'
import { today } from '../lib/dates'
import { Around, conto, fondo, serve } from '../test/app'
import { CurrentPanel, useTransactionPanel } from './panels'

afterEach(() => vi.unstubAllGlobals())

const carta = { ...conto, id: 'ca', name: 'Carta di credito', subtype: 'card' }
const vecchio = { ...conto, id: 've', name: 'Conto vecchio', archived: true }
const cibo = { id: 'cibo', name: 'Cibo', parent_id: null, system_key: null, color: '#16a34a', icon: 'utensils' }
const casa = { ...cibo, id: 'casa', name: 'Casa' }

const cena = {
  id: 't1', account_id: 'ca', date: '2026-11-03', amount: -4200, description: 'Cena', category_id: 'cibo', merchant_id: 'm1',
  merchant_name: 'Pizzeria Il Forno', note: 'in quattro', needs_review: false, draft: false, external_id: 'x1', capital_flow: false,
  fee_cost_account_id: null, cashback_bp: 150, cashback_account_id: 'cc', cashback_date: '2026-11-20', cashback_transaction_id: 't2',
  cashback_of: null, event_id: 'ev', split_id: null, transfer_id: null, leg: null, kind: 'expense', created_at: '', updated_at: '', owed: [],
} as unknown as Transaction

function Open({ tx }: { tx: Transaction }) {
  const open = useTransactionPanel()
  return <button type="button" onClick={() => open(tx)}>Apri</button>
}

async function openPanel(change: Partial<Transaction> = {}) {
  const sent = serve({
    '/accounts': { items: [conto, carta, fondo, vecchio] },
    '/categories': { items: [cibo, casa] },
    '/owed': { items: [], people: [] },
  })
  render(<Around><Open tx={{ ...cena, ...change }} /><CurrentPanel /></Around>)
  await userEvent.click(screen.getByText('Apri'))
  await screen.findAllByRole('option', { name: 'Conto corrente' })
  return sent
}

const duplicate = () => userEvent.click(screen.getByRole('button', { name: ui.actions.duplicate }))

async function save(button = ui.form.saveTransaction) {
  await userEvent.click(screen.getByText(button))
  await waitFor(() => expect(screen.queryByText(button)).toBeNull())
}

describe('duplicating a movement (issue #268)', () => {
  it('opens a new one, filled in, dated today, and saves nothing by itself', async () => {
    const sent = await openPanel()
    await duplicate()
    expect(screen.getByText(ui.form.newTransaction)).toBeTruthy()
    expect(screen.queryByRole('button', { name: ui.actions.duplicate })).toBeNull()
    const amount = screen.getByLabelText<HTMLInputElement>(ui.form.amount)
    expect(document.activeElement).toBe(amount)
    expect([amount.selectionStart, amount.selectionEnd]).toEqual([0, amount.value.length])
    expect(sent).toHaveLength(0)
    await save()
    expect(sent).toHaveLength(1)
    expect(sent[0]).toMatchObject({
      method: 'POST',
      path: '/transactions',
      body: {
        account_id: 'ca', date: today(), amount: -4200, description: 'Cena', category_id: 'cibo', merchant: 'Pizzeria Il Forno', note: 'in quattro',
        draft: false, cashback_bp: 150, cashback_account_id: 'cc', cashback_date: null, event_id: null,
      },
    })
    expect(sent[0]!.body).not.toHaveProperty('external_id')
  })

  it('leaves out the shares others owe back', async () => {
    const sent = await openPanel({ owed: [{ id: 's', person: 'Bob', amount: 1000, status: 'open' }] as unknown as Transaction['owed'] })
    await duplicate()
    await save()
    expect(sent[0]!.body).not.toHaveProperty('owed')
  })

  it('copies the parts of a split as a new split', async () => {
    const split = {
      id: 'sp', account_id: 'ca', date: '2026-11-03', amount: -4200, description: 'Spesa grande', merchant_id: null, merchant_name: null, note: '', event_id: 'ev',
      parts: [{ category_id: 'cibo', amount: -3000 }, { category_id: 'casa', amount: -1200 }],
    }
    const sent = await openPanel({ split_id: 'sp', split: split as unknown as Transaction['split'], cashback_bp: null, cashback_account_id: null, cashback_date: null })
    await duplicate()
    await save()
    expect(sent).toHaveLength(1)
    expect(sent[0]).toMatchObject({
      method: 'POST',
      path: '/splits',
      body: { account_id: 'ca', date: today(), description: 'Spesa grande', event_id: null, parts: [{ category_id: 'cibo', amount: -3000 }, { category_id: 'casa', amount: -1200 }] },
    })
    expect(sent[0]!.body).not.toHaveProperty('replaces')
  })

  it('copies a whole transfer, with its fee and who pays it', async () => {
    const transfer = { id: 'tr', from_account_id: 'cc', to_account_id: 'ca', date: '2026-11-03', amount: 5000, fee: 100, fee_account_id: 'ca', fee_cost_account_id: null, note: 'ricarica' }
    const sent = await openPanel({ kind: 'transfer', leg: 'out', transfer_id: 'tr', account_id: 'cc', transfer: transfer as unknown as Transaction['transfer'] })
    await duplicate()
    await save(ui.actions.save)
    expect(sent[0]).toMatchObject({
      method: 'POST',
      path: '/transfers',
      body: { from_account_id: 'cc', to_account_id: 'ca', date: today(), amount: 5000, fee: 100, fee_account_id: 'ca', note: 'ricarica' },
    })
  })

  it('keeps a draft a draft, without the account it does not have', async () => {
    const sent = await openPanel({ draft: true, account_id: null, cashback_bp: null, cashback_account_id: null, cashback_date: null })
    await duplicate()
    await save(ui.form.saveDraft)
    expect(sent[0]).toMatchObject({ method: 'POST', body: { draft: true, account_id: null } })
  })

  it('leaves an archived account to be chosen', async () => {
    const sent = await openPanel({ account_id: 've' })
    await duplicate()
    expect(screen.getByLabelText<HTMLSelectElement>(ui.form.account).value).toBe('')
    await userEvent.click(screen.getByText(ui.form.saveTransaction))
    expect(sent).toHaveLength(0)
  })

  it('answers to Ctrl+D (⌘D on a Mac), only on an existing movement', async () => {
    await openPanel()
    const press = () => fireEvent.keyDown(document.body, { key: 'd', ctrlKey: modKey === 'Ctrl', metaKey: modKey === '⌘' })
    expect(press()).toBe(false) // the browser's bookmark is stopped
    expect(await screen.findByText(ui.form.newTransaction)).toBeTruthy()
    expect(press()).toBe(true)
  })
})
