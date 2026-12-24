import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { Around, serve } from '../test/app'
import { MerchantsPage } from './MerchantsPage'

afterEach(() => vi.unstubAllGlobals())

const forno = { id: 'forno', name: 'Pizzeria Il Forno', transaction_count: 3, last_used: '2026-11-20', last_category_id: null }
const unused = { id: 'unused', name: 'Farmacia', transaction_count: 0, last_used: null, last_category_id: null }

async function askToDelete(name: string) {
  let gone = false
  const sent = serve({
    '/merchants': () => ({ items: gone ? [] : [forno, unused] }),
    '/recurring': { items: [{ id: 's1', merchant_id: 'forno' }, { id: 's2', merchant_id: null }] },
    'DELETE /merchants/forno': () => { gone = true; return {} },
  })
  render(<Around><MerchantsPage /></Around>)
  await userEvent.click(await screen.findByRole('button', { name }))
  const button = await screen.findByRole('button', { name: ui.actions.delete })
  await vi.waitFor(() => expect(button).toHaveProperty('disabled', false))
  await userEvent.click(button)
  return { sent, confirm: await screen.findByRole('alertdialog') }
}

// Issue #275.
describe('deleting a merchant', () => {
  it('says what uses it, then deletes it and closes the panel', async () => {
    const { sent, confirm } = await askToDelete('Pizzeria Il Forno')
    expect(confirm.textContent).toContain(ui.confirm.merchant('Pizzeria Il Forno'))
    expect(confirm.textContent).toContain(ui.confirm.merchantUsed(3, 1, 'Pizzeria Il Forno'))
    await userEvent.click(within(confirm).getByRole('button', { name: ui.actions.delete }))
    await vi.waitFor(() => expect(screen.queryByLabelText(ui.merchants.name)).toBeNull())
    expect(sent).toEqual([{ method: 'DELETE', path: '/merchants/forno', body: null }])
  })

  it('has nothing to add for one that nothing uses, and sends nothing when cancelled', async () => {
    const { sent, confirm } = await askToDelete('Farmacia')
    expect(confirm.querySelector('.confirm-body')).toBeNull()
    await userEvent.click(within(confirm).getByRole('button', { name: ui.actions.cancel }))
    expect(sent).toEqual([])
  })
})
