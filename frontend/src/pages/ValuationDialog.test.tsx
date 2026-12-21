import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '../api/types'
import { ui } from '../i18n'
import { Around, fondo, serve } from '../test/app'
import { ValuationDialog } from './ValuationDialog'

afterEach(() => vi.unstubAllGlobals())

describe('ValuationDialog', () => {
  it('names the archived account it was opened for (issue #259)', async () => {
    const vecchio = { ...fondo, id: 'fv', name: 'Fondo vecchio', archived: true }
    const sent = serve({ '/accounts': { items: [fondo] } })
    render(<Around><ValuationDialog account={vecchio as unknown as Account} onClose={() => {}} /></Around>)
    await screen.findByRole('option', { name: 'Fondo nuovo' })
    expect(screen.getByLabelText<HTMLSelectElement>(ui.form.account).selectedOptions[0]!.textContent).toBe('Fondo vecchio')
    await userEvent.type(screen.getByLabelText(ui.account.valueOfAccount), '100')
    await userEvent.click(screen.getByText(ui.account.saveValue))
    await waitFor(() => expect(sent[0]!.path).toBe('/accounts/fv/valuations'))
  })
})
