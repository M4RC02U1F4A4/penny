import { createContext, useContext, useState, type ReactNode } from 'react'
import { Calendar, ChevronDown, ChevronLeft, ChevronRight } from 'lucide-react'
import { useFirstOpening } from '../api/queries'
import { ui } from '../i18n'
import { addMonths, cap, endOfMonth, formatMonthYear, monthName, today } from '../lib/dates'
import { usePopover } from '../lib/usePopover'

/** A month ("2026-11") or a year ("2026"). */
export type PeriodValue = { kind: 'month' | 'year'; value: string }

/** The dates of a period. */
export function periodRange(p: PeriodValue): { from: string; to: string } {
  if (p.kind === 'year') return { from: `${p.value}-01-01`, to: `${p.value}-12-31` }
  return { from: `${p.value}-01`, to: endOfMonth(`${p.value}-01`) }
}

/** The period before p: the month before, or the year before. */
export function previousPeriod(p: PeriodValue): PeriodValue {
  if (p.kind === 'year') return { kind: 'year', value: String(Number(p.value) - 1) }
  return { kind: 'month', value: addMonths(`${p.value}-01`, -1).slice(0, 7) }
}

/** The period after p: the month after, or the year after. */
export function nextPeriod(p: PeriodValue): PeriodValue {
  if (p.kind === 'year') return { kind: 'year', value: String(Number(p.value) + 1) }
  return { kind: 'month', value: addMonths(`${p.value}-01`, 1).slice(0, 7) }
}

/** Which arrows of the period bar step (issue #165): never past the
 * current period. */
export function canStep(p: PeriodValue, now = today()): { prev: boolean; next: boolean } {
  const current = p.kind === 'year' ? now.slice(0, 4) : now.slice(0, 7)
  return { prev: true, next: p.value < current }
}

/** How a period reads inside a sentence: "novembre" or "2026". */
export function periodWord(p: PeriodValue): string {
  return p.kind === 'year' ? p.value : monthName(Number(p.value.slice(5, 7)))
}

export function periodLabel(p: PeriodValue): string {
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

/** A saved pick as a period: "2026-10" or "2026"; null for anything else,
 * "all" included (Resoconti's «Tutto» until issue #177). */
export function loadPick(raw: string | null): PeriodValue | null {
  if (raw && /^\d{4}-(0[1-9]|1[0-2])$/.test(raw)) return { kind: 'month', value: raw }
  if (raw && /^\d{4}$/.test(raw)) return { kind: 'year', value: raw }
  return null
}

const storageKey = (key: string) => `penny-period-${key}`

function readPick(key: string): PeriodValue | null {
  try {
    return loadPick(localStorage.getItem(storageKey(key)))
  } catch {
    return null // no storage: the current period
  }
}

/** A pick remembered in this browser (issue #167), so a reload or the app
 * reopened shows it again; the current period (null) is not saved, it
 * follows today. */
function usePick(key: string): [PeriodValue | null, (p: PeriodValue | null) => void] {
  const [chosen, setChosen] = useState<PeriodValue | null>(() => readPick(key))
  const set = (p: PeriodValue | null) => {
    setChosen(p)
    try {
      if (p) localStorage.setItem(storageKey(key), p.value)
      else localStorage.removeItem(storageKey(key))
    } catch {
      // not remembered, still applied
    }
  }
  return [chosen, set]
}

/** A period of a page of its own, the current one by default, remembered
 * under key. */
export function usePeriodState(current: () => PeriodValue, key: string): [PeriodValue, (p: PeriodValue) => void] {
  const [chosen, setChosen] = usePick(key)
  return [followToday(chosen, current()), (p) => setChosen(keepPick(p, current()))]
}

const Ctx = createContext<{ chosen: PeriodValue | null; setChosen: (p: PeriodValue | null) => void } | null>(null)

/** The period shared by Panoramica and Movimenti: the current month by
 * default, remembered like the others. */
export function PeriodProvider({ children }: { children: ReactNode }) {
  const [chosen, setChosen] = usePick('main')
  return <Ctx.Provider value={{ chosen, setChosen }}>{children}</Ctx.Provider>
}

export function usePeriod() {
  const c = useContext(Ctx)
  if (!c) throw new Error('usePeriod outside PeriodProvider')
  // Read at each render of the page, so the current month follows today.
  return { period: followToday(c.chosen, currentMonth()), setPeriod: (p: PeriodValue) => c.setChosen(keepPick(p, currentMonth())) }
}

/** The "Novembre 2026" button: months of this and last year, and every year
 * from the first account's on; monthsOnly or yearsOnly keep one column.
 * With all, it reads «Tutti i periodi» and cannot be opened: the page is
 * looking through the whole history (Movimenti's search, issue #240). */
export function PeriodPicker({ value, onChange, monthsOnly, yearsOnly, all }: { value: PeriodValue; onChange: (p: PeriodValue) => void; monthsOnly?: boolean; yearsOnly?: boolean; all?: boolean }) {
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
      <button type="button" className="btn" aria-expanded={open && !all} disabled={all} onClick={() => setOpen(!open)}>
        <Calendar />
        {all ? ui.tx.allPeriods : periodLabel(value)}
        {!all && <ChevronDown />}
      </button>
      {open && !all && (
        <div className="picker-menu" role="menu">
          {!yearsOnly && <div className="picker-col">
            {months.map((p) => (
              <button type="button" role="menuitem" key={p.value} aria-current={p.value === value.value} onClick={() => pick(p)}>
                {periodLabel(p)}
              </button>
            ))}
          </div>}
          {!monthsOnly && <div className="picker-col">
            {yearList.map((p) => (
              <button type="button" role="menuitem" key={p.value} aria-current={p.value === value.value} onClick={() => pick(p)}>
                {p.value}
              </button>
            ))}
          </div>}
        </div>
      )}
    </div>
  )
}

/** The period bar of a phone header (frame T1, issue #165): the arrows step
 * to the period before or after, the middle opens the period menu. */
export function PeriodBar({ value, onChange, monthsOnly, yearsOnly, all }: { value: PeriodValue; onChange: (p: PeriodValue) => void; monthsOnly?: boolean; yearsOnly?: boolean; all?: boolean }) {
  const step = all ? { prev: false, next: false } : canStep(value)
  return (
    <div className="mh-period">
      <button type="button" className="mh-arr" aria-label={ui.actions.prevPeriod} disabled={!step.prev} onClick={() => onChange(previousPeriod(value))}>
        <ChevronLeft />
      </button>
      <PeriodPicker value={value} onChange={onChange} monthsOnly={monthsOnly} yearsOnly={yearsOnly} all={all} />
      <button type="button" className="mh-arr" aria-label={ui.actions.nextPeriod} disabled={!step.next} onClick={() => onChange(nextPeriod(value))}>
        <ChevronRight />
      </button>
    </div>
  )
}
