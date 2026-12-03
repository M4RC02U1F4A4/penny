import { act, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import type { OwedShare } from '../../api/types'
import type { OwedDraft } from '../../lib/owed'
import { OwedBox } from './OwedBox'

function Box({ start, closed = [] }: { start: OwedDraft[]; closed?: OwedShare[] }) {
  const [rows, setRows] = useState(start)
  return <OwedBox total={12000} rows={rows} onChange={setRows} closed={closed} people={['Carla', 'Luca']} bad={[]} />
}

const yours = () => screen.getByText('A tuo carico').parentElement!.textContent

describe('who owes you a part of an expense (issue #200)', () => {
  it('shows what is left to you', () => {
    render(<Box start={[{ person: 'Carla', amount: '40' }, { person: 'Luca', amount: '40' }]} />)
    expect(yours()).toContain('40,00')
  })
  it('splits in equal parts counting you', async () => {
    render(<Box start={[{ person: 'Carla', amount: '' }, { person: 'Luca', amount: '' }]} />)
    await act(async () => screen.getByRole('button', { name: 'Dividi in parti uguali' }).click())
    expect(screen.getAllByLabelText('Importo').map((i) => (i as HTMLInputElement).value)).toEqual(['40,00', '40,00'])
    expect(yours()).toContain('40,00')
  })
  it('adds and removes a person', async () => {
    render(<Box start={[{ person: 'Carla', amount: '40' }]} />)
    await act(async () => screen.getByRole('button', { name: /Aggiungi una persona/ }).click())
    expect(screen.getAllByLabelText('Nome')).toHaveLength(2)
    fireEvent.change(screen.getAllByLabelText('Nome')[1]!, { target: { value: 'Bea' } })
    await act(async () => screen.getAllByRole('button', { name: 'Togli' })[0]!.click())
    expect(screen.getAllByLabelText('Nome').map((i) => (i as HTMLInputElement).value)).toEqual(['Bea'])
  })
  it('keeps the shares already received as lines you cannot change', () => {
    const got: OwedShare = { id: 'x', expense_id: 'e', person: 'Luca', amount: 4000, status: 'received', refund_id: 'r', forgiven_on: null }
    render(<Box start={[{ person: 'Carla', amount: '40' }]} closed={[got]} />)
    expect(screen.getByText(/Luca/).closest('.owed-done')?.textContent).toContain('ricevuto 40,00')
    expect(yours()).toContain('40,00')
  })
})
