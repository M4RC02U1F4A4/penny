import { act, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { FilterMenu } from '../../components/FilterMenu'
import { MoreFilters, noMore } from './MoreFilters'
import { FilterSheet } from './PhoneFilters'

const accounts = [
  { value: '', label: 'tutti', pinned: true },
  { value: 'cc', label: 'Conto corrente' },
]

describe('a filter as a row of the phone sheet (issue #201)', () => {
  it('shows its name and value, and opens its choices', async () => {
    const pick = vi.fn()
    render(<FilterMenu row label="Conto" value="" options={accounts} onChange={pick} />)
    const row = screen.getByRole('button', { name: /Conto/ })
    expect(row.textContent).toContain('Tutti')
    await act(async () => row.click())
    await act(async () => screen.getByRole('menuitemradio', { name: 'Conto corrente' }).click())
    expect(pick).toHaveBeenCalledWith('cc')
  })
  it('shows the chosen value without a cross', () => {
    render(<FilterMenu row label="Conto" value="cc" options={accounts} onChange={() => {}} />)
    expect(screen.getByRole('button', { name: /Conto/ }).textContent).toContain('Conto corrente')
    expect(screen.queryByRole('button', { name: /Togli il filtro/ })).toBeNull()
  })
})

describe('the «Filtri» button of the phone (issue #201)', () => {
  it('counts the active filters and opens the sheet', async () => {
    render(
      <FilterSheet count={2} onReset={() => {}} done="Mostra 4 movimenti">
        <p>le righe</p>
      </FilterSheet>,
    )
    const button = screen.getByRole('button', { name: 'Filtri' })
    expect(button.textContent).toContain('2')
    expect(screen.queryByText('le righe')).toBeNull()
    await act(async () => button.click())
    expect(screen.getByRole('dialog', { name: 'Filtri' })).toBeTruthy()
    expect(screen.getByText('le righe')).toBeTruthy()
  })
  it('has no number when nothing is filtered', () => {
    render(
      <FilterSheet count={0} onReset={() => {}} done="Fatto">
        <p />
      </FilterSheet>,
    )
    expect(screen.getByRole('button', { name: 'Filtri' }).textContent).toBe('')
  })
  it('clears every filter with «Azzera» and closes with its button', async () => {
    const reset = vi.fn()
    render(
      <FilterSheet count={1} onReset={reset} done="Mostra 4 movimenti">
        <p>le righe</p>
      </FilterSheet>,
    )
    await act(async () => screen.getByRole('button', { name: 'Filtri' }).click())
    await act(async () => screen.getByRole('button', { name: 'Azzera' }).click())
    expect(reset).toHaveBeenCalled()
    await act(async () => screen.getByRole('button', { name: 'Mostra 4 movimenti' }).click())
    expect(screen.queryByText('le righe')).toBeNull()
  })
})

describe('the other filters as a row of the sheet (issue #201)', () => {
  it('opens only amount, origin and the extras: state and event have rows of their own', async () => {
    render(<MoreFilters row value={noMore} onChange={() => {}} events={[]} listOnly />)
    await act(async () => screen.getByRole('button', { name: /Importo, origine e altro/ }).click())
    expect(screen.getByText('Origine')).toBeTruthy()
    expect(screen.getByText('Cashback e rimborsi')).toBeTruthy()
    expect(screen.queryByText('Stato')).toBeNull()
    expect(screen.queryByText('Evento')).toBeNull()
  })
})
