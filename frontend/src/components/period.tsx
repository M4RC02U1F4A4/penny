import { createContext, useContext, useState, type ReactNode } from 'react'
import { Calendar, ChevronDown } from 'lucide-react'
import { useFirstOpening } from '../api/queries'
import { ui } from '../i18n'
import { addMonths, cap, endOfMonth, formatMonthYear, monthName, today } from '../lib/dates'
import { usePopover } from '../lib/usePopover'

/** A month ("2026-11"), a year ("2026"), or, in Resoconti only, the whole
 * history (issue #161; value ""). */
export type PeriodValue = { kind: 'month' | 'year' | 'all'; value: string }

/** The dates of a period; the whole history runs from first (the first
 * account's opening, a year ago until it is known) to today. */
export function periodRange(p: PeriodValue, first?: string, now = today()): { from: string; to: string } {
  if (p.kind === 'all') return { from: first ?? addMonths(now, -12), to: now }
  if (p.kind === 'year') return { from: `${p.value}-01-01`, to: `${p.value}-12-31` }
  return { from: `${p.value}-01`, to: endOfMonth(`${p.value}-01`) }
}

/** The period before p: the month before, or the year before; the whole
 * history has none, it is itself. */
export function previousPeriod(p: PeriodValue): PeriodValue {
  if (p.kind === 'all') return p
  if (p.kind === 'year') return { kind: 'year', value: String(Number(p.value) - 1) }
  return { kind: 'month', value: addMonths(`${p.value}-01`, -1).slice(0, 7) }
}

/** How a period reads inside a sentence: "novembre" or "2026". */
export function periodWord(p: PeriodValue): string {
  if (p.kind === 'all') return ui.chartRange.labels.all!.toLowerCase()
  return p.kind === 'year' ? p.value : monthName(Number(p.value.slice(5, 7)))
}

export function periodLabel(p: PeriodValue): string {
  if (p.kind === 'all') return ui.chartRange.labels.all!
  if (p.kind === 'year') return p.value
  return cap(formatMonthYear(p.value))
}

export const currentMonth = (): PeriodValue => ({ kind: 'month', value: today().slice(0, 7) })
export const currentYear = (): PeriodValue => ({ kind: 'year', value: today().slice(0, 4) })

/** The period shown: the one picked, or the current one (null), which
 * follows today, so a page left open rolls over with the month or year. */
export function followToday(chosen: PeriodValue | null, current: PeriodValue): PeriodValue {
  return chosen ?? current
}

/** What to keep of a pick: null when it is the current period. */
export function keepPick(p: PeriodValue, current: PeriodValue): PeriodValue | null {
  return p.kind === current.kind && p.value === current.value ? null : p
}

/** A period of a page of its own, the current one by default. */
export function usePeriodState(current: () => PeriodValue): [PeriodValue, (p: PeriodValue) => void] {
  const [chosen, setChosen] = useState<PeriodValue | null>(null)
  return [followToday(chosen, current()), (p) => setChosen(keepPick(p, current()))]
}

const Ctx = createContext<{ chosen: PeriodValue | null; setChosen: (p: PeriodValue | null) => void } | null>(null)

/** The period shared by Panoramica and Movimenti: the current month by
 * default. */
export function PeriodProvider({ children }: { children: ReactNode }) {
  const [chosen, setChosen] = useState<PeriodValue | null>(null)
  return <Ctx.Provider value={{ chosen, setChosen }}>{children}</Ctx.Provider>
}

export function usePeriod() {
  const c = useContext(Ctx)
  if (!c) throw new Error('usePeriod outside PeriodProvider')
  // Read at each render of the page, so the current month follows today.
  return { period: followToday(c.chosen, currentMonth()), setPeriod: (p: PeriodValue) => c.setChosen(keepPick(p, currentMonth())) }
}

/** The "Novembre 2026" button: months of this and last year, and every year
 * from the first account's on. */
export function PeriodPicker({ value, onChange, withAll }: { value: PeriodValue; onChange: (p: PeriodValue) => void; withAll?: boolean }) {
  const { open, setOpen, ref } = usePopover()
  const now = today()
  const y = Number(now.slice(0, 4))
  const first = Math.min(y, Number((useFirstOpening() ?? now).slice(0, 4)))
  const months: PeriodValue[] = Array.from({ length: 18 }, (_, i) => ({ kind: 'month', value: addMonths(now, -i).slice(0, 7) }))
  const yearList: PeriodValue[] = Array.from({ length: y - first + 1 }, (_, i) => ({ kind: 'year', value: String(y - i) }))
  const pick = (p: PeriodValue) => {
    onChange(p)
    setOpen(false)
  }
  return (
    <div className="picker" ref={ref}>
      <button type="button" className="btn" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Calendar />
        {periodLabel(value)}
        <ChevronDown />
      </button>
      {open && (
        <div className="picker-menu" role="menu">
          <div className="picker-col">
            {months.map((p) => (
              <button type="button" role="menuitem" key={p.value} aria-current={p.value === value.value} onClick={() => pick(p)}>
                {periodLabel(p)}
              </button>
            ))}
          </div>
          <div className="picker-col">
            {yearList.map((p) => (
              <button type="button" role="menuitem" key={p.value} aria-current={p.value === value.value} onClick={() => pick(p)}>
                {p.value}
              </button>
            ))}
          </div>
          {withAll && (
            <button type="button" role="menuitem" className="picker-all" aria-current={value.kind === 'all'} onClick={() => pick({ kind: 'all', value: '' })}>
              {ui.chartRange.labels.all}
              <small>{ui.chartRange.allHint}</small>
            </button>
          )}
        </div>
      )}
    </div>
  )
}
