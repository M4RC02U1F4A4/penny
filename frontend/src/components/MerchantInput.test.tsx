import { useState } from 'react'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import type { Merchant } from '../api/types'
import { ui } from '../i18n'
import { MerchantInput } from './MerchantInput'

const merchants = [
  { id: 'm1', name: 'Caffè Roma', transaction_count: 3 },
  { id: 'm2', name: 'Supermercato', transaction_count: 5 },
] as unknown as Merchant[]

function Field() {
  const [v, setV] = useState('')
  return <MerchantInput id="m" value={v} onChange={setV} merchants={merchants} />
}

describe('MerchantInput', () => {
  it('finds a merchant ignoring accents, and still offers the name as typed', async () => {
    render(<Field />)
    await userEvent.type(screen.getByRole('combobox'), 'caffe')
    const options = screen.getAllByRole('option').map((o) => o.textContent)
    expect(options[0]).toContain('Caffè Roma')
    // The server tells merchants apart by their lower-case name only.
    expect(options).toContain(ui.form.createMerchant('caffe'))
  })

  it('offers no new merchant for an existing name in another case', async () => {
    render(<Field />)
    await userEvent.type(screen.getByRole('combobox'), 'caffè roma')
    const options = screen.getAllByRole('option').map((o) => o.textContent)
    expect(options).toHaveLength(1)
    expect(options[0]).toContain('Caffè Roma')
  })
})
