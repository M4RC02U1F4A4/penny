import { QueryClient } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { Around, conto, serve } from '../test/app'
import { AccountPage } from './AccountPage'
import { EventPage } from './EventPage'

afterEach(() => vi.unstubAllGlobals())

async function deleteIt() {
  await userEvent.click(screen.getByText(ui.actions.delete))
  const confirm = await screen.findByRole('alertdialog')
  await userEvent.click([...confirm.querySelectorAll('button')].find((b) => b.textContent === ui.actions.delete)!)
}

// Issue #257: what was deleted is gone from the lists before the dialog's
// own answer, and its page must not stay on «not found».
describe('deleting what a page shows', () => {
  it('leaves an account for Panoramica', async () => {
    let gone = false
    // The movements arrive last, after the page has seen the account go.
    const slow = async () => { await new Promise((r) => setTimeout(r, 100)); return undefined }
    serve({ '/transactions': slow, '/accounts': () => ({ items: gone ? [] : [conto] }), '/accounts/cc': () => (gone ? 404 : conto), 'DELETE /accounts/cc': () => { gone = true; return {} } })
    render(<Around at="/conti/cc"><Routes><Route path="/" element={<p>Tutti i conti</p>} /><Route path="/conti/:id" element={<AccountPage />} /></Routes></Around>)
    await userEvent.click((await screen.findAllByText(ui.accountPage.edit))[0]!)
    await deleteIt()
    expect(await screen.findByText('Tutti i conti')).toBeTruthy()
  })

  it('leaves an event for Budget, without waiting for its page', async () => {
    let gone = false
    const event = { id: 'e1', name: 'Vacanza', amount: 50000, spent: 0, start: null, end: null, icon: 'plane', color: '#3b82f6', archived: false, state: 'ongoing', transaction_count: 0, categories: [] }
    serve({ '/events/e1': () => (gone ? 404 : event), 'DELETE /events/e1': () => { gone = true; return {} } })
    // As in the app, but slow to give up on what is gone.
    const client = new QueryClient({ defaultOptions: { queries: { retry: 3, retryDelay: 5000 } } })
    render(<Around at="/budget/eventi/e1" client={client}><Routes><Route path="/budget" element={<p>Tutti i budget</p>} /><Route path="/budget/eventi/:id" element={<EventPage />} /></Routes></Around>)
    await userEvent.click((await screen.findAllByText(ui.budget.edit))[0]!)
    await deleteIt()
    expect(await screen.findByText('Tutti i budget')).toBeTruthy()
  })
})
