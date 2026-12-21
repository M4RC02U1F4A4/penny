import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Transaction } from '../api/types'
import { ErrorNotice } from '../components/ErrorNotice'
import { Around, serve } from '../test/app'
import { useTransactionPanel } from './panels'

afterEach(() => vi.unstubAllGlobals())

function Open() {
  const open = useTransactionPanel()
  return <button type="button" onClick={() => open({ id: 'cb', cashback_of: 'e' } as unknown as Transaction)}>Cashback</button>
}

describe('useTransactionPanel', () => {
  it('says so when the expense of a cashback does not come (issue #265)', async () => {
    serve({ '/transactions/e': 500 })
    render(<Around><Open /><ErrorNotice /></Around>)
    await userEvent.click(screen.getByText('Cashback'))
    expect(await screen.findByRole('alert')).toBeTruthy()
  })
})
