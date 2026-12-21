import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { Around, serve } from '../test/app'
import { CategoriesPage } from './CategoriesPage'

afterEach(() => vi.unstubAllGlobals())

const casa = { id: 'casa', name: 'Casa', parent_id: null, system_key: null, color: '#1570ef', icon: 'house', sort_order: 0, transaction_count: 0, last_used: null }

describe('a new subcategory (issue #265)', () => {
  it('is sent once, however many times Enter is pressed', async () => {
    const sent = serve({ '/categories': { items: [casa] } })
    render(<Around><CategoriesPage /></Around>)
    await userEvent.click(await screen.findByText('Casa'))
    await userEvent.click(await screen.findByText(ui.categories.addSub))
    await userEvent.type(document.querySelector<HTMLInputElement>('.sub input')!, 'Bollette{Enter}{Enter}')
    await waitFor(() => expect(sent.length).toBeGreaterThan(0))
    expect(sent).toHaveLength(1)
  })
})
