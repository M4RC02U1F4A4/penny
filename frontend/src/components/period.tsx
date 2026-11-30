import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { Calendar, ChevronDown } from 'lucide-react'
import { MONTHS, endOfMonth, today } from '../lib/dates'

/** A month ("2026-11") or a year ("2026"). */
export type PeriodValue = { kind: 'month' | 'year'; value: string }

export function periodRange(p: PeriodValue): { from: string; to: string } {
  if (p.kind === 'year') return { from: `${p.value}-01-01`, to: `${p.value}-12-31` }
  return { from: `${p.value}-01`, to: endOfMonth(`${p.value}-01`) }
}

export function periodLabel(p: PeriodValue): string {
  if (p.kind === 'year') return p.value
  const [y, m] = p.value.split('-').map(Number)
  const name = MONTHS[m! - 1]!
  return `${name.charAt(0).toUpperCase()}${name.slice(1)} ${y}`
}

const Ctx = createContext<{ period: PeriodValue; setPeriod: (p: PeriodValue) => void } | null>(null)

export function PeriodProvider({ children }: { children: ReactNode }) {
  const [period, setPeriod] = useState<PeriodValue>({ kind: 'month', value: today().slice(0, 7) })
  return <Ctx.Provider value={{ period, setPeriod }}>{children}</Ctx.Provider>
}

export function usePeriod() {
  const c = useContext(Ctx)
  if (!c) throw new Error('usePeriod outside PeriodProvider')
  return c
}

/** The "Novembre 2026" button: months of this and last year, and years. */
export function PeriodPicker({ value, onChange, years = 4 }: { value: PeriodValue; onChange: (p: PeriodValue) => void; years?: number }) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const close = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [open])
  const now = today()
  const y = Number(now.slice(0, 4))
  const m = Number(now.slice(5, 7))
  const months: PeriodValue[] = []
  for (let i = 0; i < 18; i++) {
    const total = y * 12 + (m - 1) - i
    const yy = Math.floor(total / 12)
    const mm = (total % 12) + 1
    months.push({ kind: 'month', value: `${yy}-${String(mm).padStart(2, '0')}` })
  }
  const yearList: PeriodValue[] = Array.from({ length: years }, (_, i) => ({ kind: 'year', value: String(y - i) }))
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
        </div>
      )}
    </div>
  )
}
