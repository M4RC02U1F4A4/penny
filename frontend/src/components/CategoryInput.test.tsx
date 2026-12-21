import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import type { Category } from '../api/types'
import { CategoryInput } from './CategoryInput'

const categories = ['Auto', 'Casa', 'Cibo'].map((name) => ({ id: name.toLowerCase(), name, parent_id: null, system_key: null, color: '#1570ef', icon: 'tag' })) as unknown as Category[]

describe('CategoryInput', () => {
  it.each([true, false])('keeps the current category on Enter (required: %s, issue #247)', async (required) => {
    const onChange = vi.fn()
    render(<CategoryInput id="c" value="casa" onChange={onChange} categories={categories} required={required} />)
    await userEvent.click(screen.getByRole('combobox'))
    await userEvent.keyboard('{Enter}')
    expect(onChange).toHaveBeenLastCalledWith('casa')
  })
})
