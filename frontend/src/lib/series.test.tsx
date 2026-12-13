import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import type { Account, Series } from '../api/types'
import { ui } from '../i18n'
import { seriesTitle } from './series'

const accounts = [
  { id: 'corrente', name: 'Conto corrente' },
  { id: 'carta', name: 'Carta di credito' },
] as unknown as Account[]
const transfer = { kind: 'transfer', account_id: 'corrente', to_account_id: 'carta', description: 'Saldo carta' } as unknown as Series
const gym = { kind: 'transaction', account_id: 'corrente', to_account_id: null, description: 'Palestra' } as unknown as Series
const nameless = { ...gym, description: '' } as Series

describe('seriesTitle', () => {
  it('draws a transfer as its two accounts around an arrow icon', () => {
    const { container } = render(<b>{seriesTitle(transfer, accounts)}</b>)
    const span = container.querySelector('span.rc-transfer')
    expect(span?.textContent).toBe('Conto correnteCarta di credito')
    expect(span?.querySelector('svg')).not.toBeNull()
  })

  it('names a transaction by its description, or uncategorised without one', () => {
    expect(seriesTitle(gym, accounts)).toBe('Palestra')
    expect(seriesTitle(nameless, accounts)).toBe(ui.tx.uncategorised)
  })

  it('in plain text, for a row cut by an ellipsis: an arrow character and no fallback', () => {
    expect(seriesTitle(transfer, accounts, true)).toBe('Conto corrente → Carta di credito')
    expect(seriesTitle(gym, accounts, true)).toBe('Palestra')
    expect(seriesTitle(nameless, accounts, true)).toBe('')
  })
})
