import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { DateField } from './DateField'

/** A field the way a form holds it: the date as YYYY-MM-DD. */
function Form({ start = '', onDate = () => {} }: { start?: string; onDate?: (iso: string) => void }) {
  const [date, setDate] = useState(start)
  return (
    <>
      <label htmlFor="d">Data</label>
      <DateField id="d" value={date} onChange={(iso) => (setDate(iso), onDate(iso))} />
      <output data-testid="held">{date}</output>
      <button type="button" onClick={() => setDate('2027-03-01')}>preset</button>
    </>
  )
}

const field = () => screen.getByLabelText('Data') as HTMLInputElement

describe('DateField (issue #206)', () => {
  it('shows the date day first, whatever the browser', () => {
    render(<Form start="2026-11-30" />)
    expect(field().value).toBe('30/11/2026')
    expect(field().placeholder).toBe(ui.form.datePlaceholder)
  })

  it('takes a date typed day first, the separators coming by themselves', async () => {
    const onDate = vi.fn()
    render(<Form onDate={onDate} />)
    await userEvent.type(field(), '15012027')
    expect(field().value).toBe('15/01/2027')
    expect(screen.getByTestId('held').textContent).toBe('2027-01-15')
    expect(onDate).toHaveBeenLastCalledWith('2027-01-15')
  })

  it('holds no date while what is typed is not one, and says so on leaving the field', async () => {
    render(<Form start="2026-11-30" />)
    await userEvent.clear(field())
    await userEvent.type(field(), '31022027')
    expect(screen.getByTestId('held').textContent).toBe('')
    expect(screen.queryByText(ui.form.invalidDate)).toBeNull()
    fireEvent.blur(field())
    expect(screen.getByText(ui.form.invalidDate)).toBeTruthy()
    expect(field().getAttribute('aria-invalid')).toBe('true')
  })

  it('writes a short date out in full on leaving the field', async () => {
    render(<Form />)
    await userEvent.type(field(), '5/1/27')
    fireEvent.blur(field())
    expect(field().value).toBe('05/01/2027')
    expect(screen.getByTestId('held').textContent).toBe('2027-01-05')
  })

  it('follows a date the form sets by itself', async () => {
    render(<Form start="2026-11-30" />)
    await userEvent.click(screen.getByText('preset'))
    expect(field().value).toBe('01/03/2027')
  })

  it('takes the date picked in the calendar', () => {
    render(<Form />)
    const picker = document.querySelector('input[type="date"]') as HTMLInputElement
    fireEvent.change(picker, { target: { value: '2026-12-24' } })
    expect(field().value).toBe('24/12/2026')
    expect(screen.getByTestId('held').textContent).toBe('2026-12-24')
  })

  it('opens the calendar from its button', async () => {
    render(<Form />)
    const picker = document.querySelector('input[type="date"]') as HTMLInputElement & { showPicker: () => void }
    picker.showPicker = vi.fn()
    await userEvent.click(screen.getByRole('button', { name: ui.form.pickDate }))
    expect(picker.showPicker).toHaveBeenCalled()
  })

  it('keeps its form from saving what is not a date as no date (issue #245)', async () => {
    const save = vi.fn((e: { preventDefault: () => void }) => e.preventDefault())
    render(
      <form onSubmit={save} noValidate>
        <Form start="2027-12-31" />
        <button type="submit">Salva</button>
      </form>,
    )
    await userEvent.clear(field())
    await userEvent.type(field(), '31092027')
    await userEvent.click(screen.getByText('Salva'))
    expect(save).not.toHaveBeenCalled()
    expect(screen.getByText(ui.form.invalidDate)).toBeTruthy()
    expect(document.activeElement).toBe(field())
    // Emptied, it is no date on purpose.
    await userEvent.clear(field())
    await userEvent.click(screen.getByText('Salva'))
    expect(save).toHaveBeenCalledOnce()
  })
})
