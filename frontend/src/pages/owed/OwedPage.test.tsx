import { act, render, screen } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import type { OwedItem } from '../../api/types'
import { ConfirmProvider } from '../../components/Confirm'
import { OwedCard, OwedList } from './OwedPage'

const item = (id: string, person: string, amount: number, date: string, merchant: string): OwedItem => ({
  id, expense_id: 'e' + id, person, amount, status: 'open', refund_id: null, forgiven_on: null,
  expense: { id: 'e' + id, account_id: 'cc', date, amount: -12000, description: '', merchant_name: merchant, category_id: null },
})
const items = [
  item('a', 'Carla', 4000, '2026-11-12', 'Pizzeria Il Forno'),
  item('b', 'Luca', 4000, '2026-11-12', 'Pizzeria Il Forno'),
  item('c', 'Luca', 2500, '2026-11-06', 'Carburante gita'),
]

const wrap = (node: React.ReactNode) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <ConfirmProvider>
        <MemoryRouter>{node}</MemoryRouter>
      </ConfirmProvider>
    </QueryClientProvider>,
  )

describe('the Da ricevere card of the overview (issue #200)', () => {
  it('shows the total and who owes it', () => {
    wrap(<OwedCard items={items} />)
    expect(screen.getByText('105,00 €')).toBeTruthy()
    expect(screen.getByText('da Carla e Luca')).toBeTruthy()
  })
  it('is not there when nothing is owed', () => {
    const { container } = wrap(<OwedCard items={[]} />)
    expect(container.textContent).toBe('')
  })
})

describe('the Da ricevere list (issue #200)', () => {
  it('groups the shares by person, the old ones marked late', () => {
    wrap(<OwedList items={items} today="2026-12-03" onReceive={() => {}} />)
    const luca = screen.getByText('Luca').closest('.owed-person')!
    expect(luca.textContent).toContain('65,00')
    expect(luca.textContent).toContain('Carburante gita')
    expect(luca.querySelector('.late')?.textContent).toBe('da 27 giorni')
    expect(screen.getByText('Carla').closest('.owed-person')!.querySelector('.late')).toBeNull()
  })
  it('receives everything a person owes with one button', async () => {
    const receive = vi.fn()
    wrap(<OwedList items={items} today="2026-12-03" onReceive={receive} />)
    const luca = screen.getByText('Luca').closest('.owed-person')! as HTMLElement
    await act(async () => (luca.querySelector('button.btn.dark') as HTMLButtonElement).click())
    expect(receive).toHaveBeenCalledWith('Luca', ['b', 'c'], false)
  })
})
