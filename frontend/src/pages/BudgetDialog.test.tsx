import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Budget } from '../api/types'
import { ui } from '../i18n'
import { Around, serve } from '../test/app'
import { BudgetDialog } from './BudgetDialog'

afterEach(() => vi.unstubAllGlobals())

describe('BudgetDialog', () => {
  it('changes a budget that has not started from its start (issue #256)', async () => {
    const sent = serve({ '/categories': { items: [{ id: 'casa', name: 'Casa', parent_id: null, system_key: null }] } })
    const budget = { id: 'b', category_id: 'casa', period: 'month', start: '2099-06-01', end: null, carry: true, archived: false,
      amounts: [{ from: '2099-06-01', amount: 20000, reset_carry: false }] } as unknown as Budget
    render(<Around><BudgetDialog budget={budget} onClose={() => {}} /></Around>)
    const amount = screen.getByRole<HTMLInputElement>('textbox')
    expect(amount.value).toBe('200,00')
    await userEvent.clear(amount)
    await userEvent.type(amount, '250')
    await userEvent.click(screen.getByText(ui.actions.save))
    await waitFor(() => expect(sent[0]).toMatchObject({ path: '/budgets/b', body: { amounts: [{ from: '2099-06-01', amount: 25000 }] } }))
  })
})
