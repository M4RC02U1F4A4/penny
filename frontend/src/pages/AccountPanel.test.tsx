import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '../api/types'
import { ui } from '../i18n'
import { Around, conto, serve } from '../test/app'
import { AccountDialog } from './AccountPanel'

afterEach(() => vi.unstubAllGlobals())

const dialog = (account?: object) => render(<Around><AccountDialog account={account as Account | undefined} onClose={() => {}} /></Around>)
const pressed = (name: string) => screen.getByRole('button', { name }).getAttribute('aria-pressed')

describe('the opening balance (issue #253)', () => {
  it('is in credit unless said otherwise', async () => {
    const sent = serve({})
    dialog()
    expect(pressed(ui.account.inCredit)).toBe('true')
    await userEvent.type(screen.getByLabelText(ui.account.openingBalance), '250')
    await userEvent.click(screen.getByText(ui.account.create))
    await waitFor(() => expect(sent[0]).toMatchObject({ body: { opening_balance: 25000 } }))
  })

  it('takes its sign from the button', async () => {
    const sent = serve({})
    dialog()
    await userEvent.type(screen.getByLabelText(ui.account.openingBalance), '250')
    await userEvent.click(screen.getByText(ui.account.overdrawn))
    await userEvent.click(screen.getByText(ui.account.create))
    await waitFor(() => expect(sent[0]).toMatchObject({ body: { opening_balance: -25000 } }))
  })

  it('of an overdrawn account opens without its minus and keeps it', async () => {
    const sent = serve({})
    dialog({ ...conto, opening_balance: -25000 })
    expect(screen.getByLabelText<HTMLInputElement>(ui.account.openingBalance).value).toBe('250,00')
    expect(pressed(ui.account.overdrawn)).toBe('true')
    await userEvent.click(screen.getByText(ui.actions.save))
    await waitFor(() => expect(sent[0]).toMatchObject({ body: { opening_balance: -25000 } }))
  })
})
