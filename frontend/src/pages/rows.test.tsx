import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Around, conto, serve } from '../test/app'
import { CategoriesPage } from './CategoriesPage'
import { MerchantsPage } from './MerchantsPage'
import { RecurringPage } from './RecurringPage'

afterEach(() => vi.unstubAllGlobals())

const casa = { id: 'casa', name: 'Casa', parent_id: null, system_key: null, color: '#1570ef', icon: 'house', sort_order: 0, transaction_count: 0, last_used: null }

describe('rows from the keyboard (issue #266)', () => {
  it.each([
    ['a category', <CategoriesPage key="c" />, 'Casa'],
    ['a merchant', <MerchantsPage key="m" />, 'Supermercato'],
    ['a series', <RecurringPage key="r" />, 'Affitto'],
  ])('opens %s with Enter', async (_, page, name) => {
    serve({
      '/accounts': { items: [conto] },
      '/categories': { items: [casa] },
      '/merchants': { items: [{ id: 'm', name: 'Supermercato', transaction_count: 1, last_used: null, last_category_id: null }] },
      '/recurring': { items: [{ id: 's', kind: 'transaction', account_id: 'cc', to_account_id: null, amount: -50000, fee: 0, description: 'Affitto', category_id: null, every_n: 1, unit: 'month',
        anchor_date: '2026-11-30', start_date: '2026-11-30', end_date: null, weekend_shift: 'none', active: true, auto_post: true, next_due: null, pending: [] }] },
    })
    render(<Around>{page}</Around>)
    const button = await screen.findByRole('button', { name })
    button.focus()
    await userEvent.keyboard('{Enter}')
    await waitFor(() => expect(document.querySelector('.panel')).toBeTruthy())
  })
})
