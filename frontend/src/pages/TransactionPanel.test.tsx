import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { Around, conto, fondo, serve } from '../test/app'
import { TransactionPanel } from './TransactionPanel'

const fees = { id: 'costi', name: 'Spese di gestione', parent_id: null, system_key: 'investment_fees', color: '#64748b', icon: 'landmark' }

afterEach(() => vi.unstubAllGlobals())

async function open() {
  const sent = serve({ '/accounts': { items: [conto, fondo] }, '/categories': { items: [fees] }, '/owed': { items: [], people: [] } })
  const onClose = vi.fn()
  render(<Around><TransactionPanel tx={null} preset={{ kind: 'expense', account: 'cc', date: '2026-12-01' }} onClose={onClose} /></Around>)
  await waitFor(() => expect(screen.getByLabelText<HTMLSelectElement>(ui.form.account).value).toBe('cc'))
  await userEvent.type(screen.getByLabelText(ui.form.amount), '12')
  return { sent, onClose }
}

describe('saving a movement whose boxes went away (issue #255)', () => {
  it('leaves out the split when the account cannot have one', async () => {
    const { sent, onClose } = await open()
    await userEvent.click(screen.getByRole('switch', { name: new RegExp(ui.form.split) }))
    await userEvent.selectOptions(screen.getByLabelText(ui.form.account), 'fo')
    await userEvent.click(screen.getByText(ui.form.saveTransaction))
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(sent).toHaveLength(1)
    expect(sent[0]).toMatchObject({ path: '/transactions', body: { account_id: 'fo', amount: -1200 } })
  })

  it('leaves out the shares owed back on a management cost', async () => {
    const { sent, onClose } = await open()
    await userEvent.click(screen.getByRole('switch', { name: new RegExp(ui.owed.toggle.slice(0, 12)) }))
    await userEvent.click(screen.getByLabelText(ui.form.category))
    await userEvent.click(await screen.findByRole('option', { name: 'Spese di gestione' }))
    await userEvent.click(screen.getByText(ui.form.saveTransaction))
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(sent[0]).toMatchObject({ path: '/transactions', body: { category_id: 'costi', fee_cost_account_id: 'fo' } })
    expect(sent[0]!.body).not.toHaveProperty('owed')
  })
})
