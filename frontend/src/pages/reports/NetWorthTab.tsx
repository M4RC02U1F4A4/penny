import { useEffect, type CSSProperties } from 'react'
import { LoadError } from '../../components/LoadError'
import { area, line } from 'd3-shape'
import { useAccounts, useFirstOpening, useNetWorthFull, type Period } from '../../api/queries'
import { ChartRangePicker, chartWindow, useChartRange } from '../../components/ChartRange'
import type { Account, AccountValue, Point } from '../../api/types'
import { Icon } from '../../components/Icon'
import { ui } from '../../i18n'
import { csvAmount, toCSV } from '../../lib/csv'
import { daysBetween, formatLong, shortMonth, today } from '../../lib/dates'
import { formatBP, formatCents } from '../../lib/money'
import { usePhone } from '../../lib/usePhone'
import { axisK, axisRoom, niceStep, stepTicks } from '../../components/charts/ticks'

/** About four ticks covering lo–hi, the step taken from the range so a
 * net worth that is never positive does not draw one tick per cent
 * (issue #24). */
export function axisTicks(lo: number, hi: number): { step: number; min: number; max: number; ticks: number[] } {
  const step = niceStep((hi - lo) / 4)
  return { step, ...stepTicks(lo, hi, step) }
}

/** Net worth over time: cash at the bottom, investments stacked on it, the
 * total as a line (frame 17). On a phone it is drawn at the phone's width,
 * so its text keeps its size (issue #269). */
export function NetWorthChart({ points }: { points: Point[] }) {
  const phone = usePhone()
  const W = phone ? 330 : 1000
  const H = 230
  const bottom = 22
  if (points.length === 0) return null
  const hi = Math.max(1, ...points.map((p) => Math.max(p.value, p.cash)))
  const lo = Math.min(0, ...points.map((p) => Math.min(p.value, p.cash)))
  const { min, max, ticks } = axisTicks(lo, hi)
  const left = axisRoom(ticks.map(axisK))
  const x = (i: number) => left + (points.length === 1 ? W - left : (i / (points.length - 1)) * (W - left))
  const y = (v: number) => 8 + ((max - v) / (max - min)) * (H - 8 - bottom)
  const cash = area<Point>().x((_, i) => x(i)).y0(y(0)).y1((p) => y(p.cash))(points) ?? ''
  const inv = area<Point>().x((_, i) => x(i)).y0((p) => y(p.cash)).y1((p) => y(p.value))(points) ?? ''
  const total = line<Point>().x((_, i) => x(i)).y((p) => y(p.value))(points) ?? ''
  const cashLine = line<Point>().x((_, i) => x(i)).y((p) => y(p.cash))(points) ?? ''
  const months = points.filter((p, i) => i === 0 || p.date.slice(5, 7) !== points[i - 1]!.date.slice(5, 7))
  // Over more than a year ("Tutto", issue #161) a label per month would
  // overlap: the axis names the years, at their first point.
  const long = months.length > 13
  const marks = long ? points.filter((p, i) => i === 0 || p.date.slice(0, 4) !== points[i - 1]!.date.slice(0, 4)) : months
  // As many names as fit side by side.
  const every = Math.ceil(marks.length / (phone ? 7 : 24))
  const short = phone && !long && marks.length > 7
  const last = points[points.length - 1]!
  return (
    <svg viewBox={`0 0 ${W} ${H}`} width="100%" className="nw-chart" role="img">
      {ticks.map((t) => (
        <g key={t}>
          <line x1={left} x2={W} y1={y(t)} y2={y(t)} stroke="var(--inset)" />
          <text x={left - 8} y={y(t) + 4} textAnchor="end" className="axis">
            {axisK(t)}
          </text>
        </g>
      ))}
      <path d={cash} fill="color-mix(in srgb, var(--blue) 12%, transparent)" />
      <path d={cashLine} fill="none" stroke="var(--blue)" strokeWidth={1.5} />
      <path d={inv} fill="color-mix(in srgb, #d97706 10%, transparent)" />
      <path d={total} fill="none" stroke="var(--p)" strokeWidth={2} />
      <circle cx={x(points.length - 1)} cy={y(last.value)} r={3.5} fill="var(--p)" />
      {marks.filter((_, i) => short || i % every === 0).map((p) => (
        <text key={p.date} x={x(points.indexOf(p))} y={H - 4} textAnchor="middle" className="axis-x">
          {long ? p.date.slice(0, 4) : short ? shortMonth(p.date).charAt(0).toUpperCase() : shortMonth(p.date)}
        </text>
      ))}
    </svg>
  )
}

function AccountsTable({ title, accounts, values, labelStart, labelEnd, totalLabel, note, todayOnly }: {
  /** The whole history (issue #161): every account starts from nothing,
   * so only today's values tell anything. */
  todayOnly?: boolean
  title: string
  accounts: Account[]
  values: AccountValue[]
  labelStart: string
  labelEnd: string
  totalLabel: string
  note?: string
}) {
  const rows = accounts
    .map((a) => ({ a, v: values.find((x) => x.account_id === a.id) }))
    .filter((r) => r.v && (!r.a.archived || r.v.start !== 0 || r.v.end !== 0))
  const sum = (f: (v: AccountValue) => number) => rows.reduce((s, r) => s + f(r.v!), 0)
  const start = sum((v) => v.start)
  const end = sum((v) => v.end)
  return (
    <div className="card rep-table-card nw-card">
      <div className="rep-scroll">
      <table className="rep-table nw-table">
        <thead>
          <tr>
            <th>{title}</th>
            {!todayOnly && <th>{labelStart}</th>}
            <th>{labelEnd}</th>
            {!todayOnly && <th>{ui.reports.colChange}</th>}
          </tr>
        </thead>
        <tbody>
          {rows.map(({ a, v }) => {
            const d = v!.end - v!.start
            return (
              <tr key={a.id} className={a.archived ? 'archived' : ''}>
                <td>
                  <span className="cat-cell">
                    <span className="ic sq" style={{ '--c': a.color } as CSSProperties}>
                      <Icon name={a.icon} />
                    </span>
                    {a.name}
                    {a.archived && <span className="tag">{ui.accountPage.archived}</span>}
                  </span>
                </td>
                {!todayOnly && <td className={`num ${v!.start < 0 ? 'down' : ''}`}>{a.kind === 'investment' && v!.start === 0 ? '—' : formatCents(v!.start)}</td>}
                <td className={`num ${v!.end < 0 ? 'down' : ''}`}>{formatCents(v!.end)}</td>
                {!todayOnly && <td className={`num ${a.archived ? '' : d >= 0 ? 'up' : 'down'}`}>{formatCents(d, { sign: true })}</td>}
              </tr>
            )
          })}
          <tr className="sum-row">
            <td>{totalLabel}</td>
            {!todayOnly && <td className={`num ${start < 0 ? 'down' : ''}`}>{formatCents(start)}</td>}
            <td className={`num ${end < 0 ? 'down' : ''}`}>{formatCents(end)}</td>
            {!todayOnly && <td className={`num ${end - start >= 0 ? 'up' : 'down'}`}>{formatCents(end - start, { sign: true })}</td>}
          </tr>
        </tbody>
      </table>
      </div>
      {note && !todayOnly && <p className="muted nw-note">{note}</p>}
    </div>
  )
}

export function netWorthCSV(points: Point[]): string {
  return toCSV([[ui.reports.csvDate, ui.reports.legendTotal, ui.reports.legendCash, ui.reports.legendInvestments], ...points.map((p) => [p.date, csvAmount(p.value), csvAmount(p.cash), csvAmount(p.investment)])])
}

/** Patrimonio: the period is the chart's own range, the overview's picker
 * (issue #174); the cards and the tables follow it. */
export function NetWorthTab({ onCSV }: { onCSV: (csv: (() => string) | null, window?: { from: string; to: string }) => void }) {
  const now = today()
  const first = useFirstOpening()
  const [range, setRange] = useChartRange(now, 'reports')
  const win = chartWindow(range, now, first)
  const period: Period = { from: win.from, to: win.to }
  // Three years of a shorter history are all of it (issue #271).
  const whole = range === 'all' || (range === 'm36' && win.from === first)
  const to = period.to < now ? period.to : now
  const q = useNetWorthFull({ from: period.from, to })
  const data = q.data
  const accounts = useAccounts(true).data ?? []
  useEffect(() => {
    if (!data) return
    // The file is named with the chart's window, not the page's period.
    onCSV(() => netWorthCSV(data.items), { from: period.from, to })
    return () => onCSV(null)
  }, [data, onCSV, period.from, to])
  if (q.isError) return <LoadError error={q.error} className="card" />
  if (!data) return null
  const days = daysBetween(period.from, to) + 1
  const sampling = days <= 92 ? 'day' : days <= 731 ? 'week' : 'month'
  // The whole history (issue #161) starts from the first point, opening
  // balances included: the day before it everything is zero.
  const firstPoint = data.items[0]
  const startValue = whole ? (firstPoint?.value ?? 0) : data.accounts.reduce((s, a) => s + a.start, 0)
  const endValue = data.items[data.items.length - 1]?.value ?? 0
  const change = endValue - startValue
  const bp = startValue > 0 ? Math.round((change / startValue) * 10000) : null
  const before = period.from.slice(0, 4) !== String(Number(period.from.slice(0, 4))) ? '' : String(Number(period.from.slice(0, 4)) - 1)
  const startPoint = period.from.endsWith('-01-01') ? before : shortMonth(period.from, true)
  const startLabel = period.from.endsWith('-01-01') ? ui.time.endOf(before) : startPoint
  const isToday = to === now
  return (
    <>
      <p className="muted small rep-meta">
        {ui.reports.allAccountsArchived} · {ui.reports.sampling[sampling]}
      </p>
      <div className="rep-cards three">
        <div className="card">
          <div className="lbl">{whole && firstPoint ? ui.reports.nwFirst(formatLong(firstPoint.date)) : ui.reports.nwStart(startLabel)}</div>
          <div className="big num">{formatCents(startValue, { currency: true })}</div>
        </div>
        <div className="card">
          <div className="lbl">{isToday ? ui.reports.nwEnd : ui.reports.nwEndOf(to)}</div>
          <div className="big num">{formatCents(endValue, { currency: true })}</div>
        </div>
        <div className="card">
          <div className="lbl">
            {whole && firstPoint
              ? ui.reports.nwSince(formatLong(firstPoint.date))
              : range.startsWith('y')
                ? ui.reports.nwChange(range.slice(1))
                : ui.reports.nwSince(formatLong(period.from))}
          </div>
          <div className={`big num ${change >= 0 ? 'up' : 'down'}`}>
            {formatCents(change, { sign: true, currency: true })} <span className="pct">{formatBP(bp, { sign: true })}</span>
          </div>
        </div>
      </div>
      <div className="card">
        <div className="card-hd">
          <h2>{ui.reports.nwChart}</h2>
          <span className="legend-row">
            <span><i style={{ background: 'var(--p)', height: 3 }} />{ui.reports.legendTotal}</span>
            <span><i style={{ background: 'color-mix(in srgb, #d97706 25%, transparent)' }} />{ui.reports.legendInvestments}</span>
            <span><i style={{ background: 'color-mix(in srgb, var(--blue) 25%, transparent)' }} />{ui.reports.legendCash}</span>
            <ChartRangePicker value={range} onChange={setRange} now={now} first={first} />
          </span>
        </div>
        <NetWorthChart points={data.items} />
      </div>
      <div className="acc-grid">
        <AccountsTable title={ui.nav.cash} accounts={accounts.filter((a) => a.kind === 'cash')} values={data.accounts}
          labelStart={ui.reports.colStart(startPoint)} labelEnd={isToday ? ui.reports.colEnd : ui.reports.colEndOf(to)} totalLabel={ui.reports.totalCash} todayOnly={whole} />
        <AccountsTable title={ui.nav.investmentsGroup} accounts={accounts.filter((a) => a.kind === 'investment')} values={data.accounts}
          labelStart={ui.reports.colStart(startPoint)} labelEnd={isToday ? ui.reports.colEnd : ui.reports.colEndOf(to)} totalLabel={ui.reports.totalInvestments}
          note={ui.reports.investNote} todayOnly={whole} />
      </div>
    </>
  )
}
