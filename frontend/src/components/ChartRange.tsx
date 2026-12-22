import { useState } from 'react'
import { Calendar, Check, ChevronDown } from 'lucide-react'
import { ui } from '../i18n'
import { addDays, addMonths, daysBetween, formatDayMonth, formatMonthYear, shortMonth, startOfMonth } from '../lib/dates'
import { usePopover } from '../lib/usePopover'

/** The period of a net worth chart (issue #19): a rolling window, a whole
 * calendar year ("y2026"), or everything. */
export type ChartRange = 'd30' | 'm6' | 'm12' | 'm36' | 'all' | `y${number}`

const ROLLING: ChartRange[] = ['d30', 'm6', 'm12', 'm36']
const KEY = 'penny-chart-range'

/** The data to ask for (from–to) and the axis it is drawn on (from–axisTo):
 * a year's axis runs to 31 December even while the year is under way. The
 * last 3 years start from the first opening when that is later (issue #271). */
export function chartWindow(r: ChartRange, now: string, first?: string): { from: string; to: string; axisTo: string } {
  if (r.startsWith('y')) {
    const y = r.slice(1)
    const end = `${y}-12-31`
    return { from: `${y}-01-01`, to: end < now ? end : now, axisTo: end }
  }
  if (r === 'm36') {
    const start = addMonths(startOfMonth(now), -35)
    return { from: first && first > start && first < now ? first : start, to: now, axisTo: now }
  }
  const from =
    r === 'd30' ? addDays(now, -29) : r === 'm6' ? addMonths(now, -6) : r === 'm12' ? addMonths(startOfMonth(now), -11) : (first ?? addMonths(now, -12))
  return { from: from < now ? from : addDays(now, -1), to: now, axisTo: now }
}

/** The headline and its change for a chart period (issue #108): the value
 * at `at` (the end of the window: today, or 31 December of a past year)
 * against the value at `base`, the day before the window starts. `base` is
 * null when the window starts before `first` (the first opening): there is
 * nothing to compare with, so no change is shown. `label` names `base`. */
export interface ChartChange {
  at: string
  past: boolean
  base: string | null
  label: string
}

export function chartChange(r: ChartRange, now: string, first?: string): ChartChange {
  const win = chartWindow(r, now, first)
  const day = addDays(win.from, -1)
  const base = r === 'all' || (first !== undefined && day < first) ? null : day
  const when = r.startsWith('y')
    ? ui.time.endOf(String(Number(r.slice(1)) - 1))
    : r === 'm12' || r === 'm36'
      ? ui.time.endOf(formatMonthYear(day))
      : ui.chartRange.ago[r] ?? ''
  return { at: win.to, past: win.to < now, base, label: ui.overview.comparedTo(when) }
}

export function chartRangeLabel(r: ChartRange): string {
  return r.startsWith('y') ? ui.chartRange.year(r.slice(1)) : ui.chartRange.labels[r]!
}

/** The first of the month that starts nearest to a date. */
function nearestMonthStart(date: string): string {
  const start = startOfMonth(date)
  const next = addMonths(start, 1)
  return daysBetween(start, date) <= daysBetween(date, next) ? start : next
}

/** Five labels along the axis, at 0, 25, 50, 75 and 100% of its days: days
 * for a short range; otherwise the ends' months, and between them the month
 * that starts nearest to each quarter. Past a year the same month comes
 * back, so every label tells its year (issue #271). */
export function axisLabels(from: string, to: string): string[] {
  const days = daysBetween(from, to)
  const at = (i: number) => addDays(from, Math.round((days * i) / 4))
  if (days <= 62) return [0, 1, 2, 3, 4].map((i) => formatDayMonth(at(i)))
  return [0, 1, 2, 3, 4].map((i) => (i === 0 || i === 4 ? shortMonth(at(i), true) : shortMonth(nearestMonthStart(at(i)), days > 366)))
}

function load(now: string, key: string): ChartRange {
  try {
    const v = localStorage.getItem(key)
    if (v && /^(d30|m6|m12|m36|all|y\d{4})$/.test(v)) return v as ChartRange
  } catch {
    // no storage: the default
  }
  return `y${Number(now.slice(0, 4))}`
}

/** The chosen range, remembered in this browser; the first time, the
 * current year. A chart with a name of its own (Resoconti › Patrimonio,
 * issue #174) keeps its choice apart from the overview's. */
export function useChartRange(now: string, name?: string): [ChartRange, (r: ChartRange) => void] {
  const key = name ? `${KEY}-${name}` : KEY
  const [r, setR] = useState<ChartRange>(() => load(now, key))
  const set = (v: ChartRange) => {
    setR(v)
    try {
      localStorage.setItem(key, v)
    } catch {
      // not remembered, still applied
    }
  }
  return [r, set]
}

/** The dropdown of frame 26: Ultimi 30 giorni / 6 mesi / 12 mesi / 3 anni, every
 * year from the first one to now, Tutto. */
export function ChartRangePicker({ value, onChange, now, first }: { value: ChartRange; onChange: (r: ChartRange) => void; now: string; first?: string }) {
  const { open, setOpen, ref } = usePopover()
  const last = Number(now.slice(0, 4))
  const firstYear = Math.min(last, Number((first ?? now).slice(0, 4)))
  const years: ChartRange[] = []
  for (let y = last; y >= firstYear; y--) years.push(`y${y}`)
  const item = (r: ChartRange, label: string, hint?: string) => (
    <button
      type="button"
      role="menuitemradio"
      aria-checked={r === value}
      key={r}
      onClick={() => {
        onChange(r)
        setOpen(false)
      }}
    >
      <span>{label}</span>
      {hint && <small>{hint}</small>}
      {r === value && <Check />}
    </button>
  )
  return (
    <div className="picker chart-range" ref={ref}>
      <button type="button" className="btn sm" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Calendar />
        {chartRangeLabel(value)}
        <ChevronDown />
      </button>
      {open && (
        <div className="chart-range-menu" role="menu">
          <h6>{ui.chartRange.rolling}</h6>
          {ROLLING.map((r) => item(r, ui.chartRange.short[r]!))}
          <hr />
          <h6>{ui.chartRange.wholeYear}</h6>
          {years.map((r) => item(r, r.slice(1), r === `y${last}` ? ui.chartRange.untilToday : undefined))}
          <hr />
          {item('all', ui.chartRange.labels.all!, ui.chartRange.allHint)}
        </div>
      )}
    </div>
  )
}
