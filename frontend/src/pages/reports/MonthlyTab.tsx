import { useEffect } from 'react'
import { LoadError } from '../../components/LoadError'
import { useSummaryMonths, type Period } from '../../api/queries'
import type { MonthSummary } from '../../api/types'
import { ui } from '../../i18n'
import { csvAmount, toCSV } from '../../lib/csv'
import { shortMonth, today } from '../../lib/dates'
import { formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'
import { usePhone } from '../../lib/usePhone'
import { axisK, axisRoom, stepTicks } from '../../components/charts/ticks'
import { monthShown } from '../../lib/reports'
import { SummaryCards } from './SummaryCards'

const COLORS = { income: 'var(--green)', expenses: 'var(--p)', invested: '#0d9488', left: 'var(--blue)' }

/** What went into investments in a month: the money invested and the
 * management costs. */
const intoInvestments = (m: MonthSummary) => m.summary.invested + m.summary.investment_fees

/** Grouped bars per month (income, expenses, investments) and a line of what
 * was left on the accounts (frame 16). A phone gets a drawing of its own
 * width, or the text would be scaled down with it (issue #269): thousands
 * on the axis, and a letter per month when they are many. */
export function MonthlyChart({ months }: { months: MonthSummary[] }) {
  const hidden = usePrivate()
  const phone = usePhone()
  const W = phone ? 330 : 1000
  const H = 220
  const top = 10
  const bottom = 24
  const values = months.flatMap((m) => [m.summary.income, m.summary.expenses, Math.abs(intoInvestments(m)), m.summary.left_over])
  const hi = Math.max(1, ...values)
  const lo = Math.min(0, ...months.map((m) => m.summary.left_over))
  const step = Math.pow(10, Math.floor(Math.log10(hi))) * (hi / Math.pow(10, Math.floor(Math.log10(hi))) > 5 ? 2 : 1)
  const { min, max, ticks } = stepTicks(lo, hi, step)
  const tick = (v: number) => (phone ? axisK(v) : formatCents(v, { cents: 'ifAny' }))
  const left = axisRoom(ticks.map(tick))
  const y = (v: number) => top + ((max - v) / (max - min)) * (H - top - bottom)
  const slot = (W - left) / Math.max(1, months.length)
  const bw = Math.min(18, slot / 5)
  const gap = Math.min(3, slot / 14)
  const linePts = months.map((m, i) => `${left + slot * i + slot / 2},${y(m.summary.left_over)}`)
  return (
    <svg viewBox={`0 0 ${W} ${H}`} width="100%" className="monthly-chart" role="img">
      {ticks.map((t) => (
        <g key={t}>
          <line x1={left} x2={W} y1={y(t)} y2={y(t)} stroke="var(--inset)" />
          <text x={left - 8} y={y(t) + 4} textAnchor="end" className="axis">
            {tick(t)}
          </text>
        </g>
      ))}
      {months.map((m, i) => {
        const cx = left + slot * i + slot / 2
        const bars: [number, string][] = [
          [m.summary.income, COLORS.income],
          [m.summary.expenses, COLORS.expenses],
          [Math.max(0, intoInvestments(m)), COLORS.invested],
        ]
        return (
          <g key={m.start}>
            {bars.map(([v, c], j) => (
              <rect key={j} x={cx - 1.5 * bw - gap + j * (bw + gap)} y={y(v)} width={bw} height={Math.max(0, y(0) - y(v))} fill={c} rx={2}>
                {!hidden && <title>{formatCents(v)}</title>}
              </rect>
            ))}
            <text x={cx} y={H - 6} textAnchor="middle" className="axis-x">
              {phone && months.length > 7 ? shortMonth(m.start).charAt(0).toUpperCase() : shortMonth(m.start)}
            </text>
          </g>
        )
      })}
      <polyline points={linePts.join(' ')} fill="none" stroke={COLORS.left} strokeWidth={1.5} />
      {months.map((m, i) => (
        <circle key={m.start} cx={left + slot * i + slot / 2} cy={y(m.summary.left_over)} r={phone ? 3 : 3.5} fill={COLORS.left} stroke="var(--container)" strokeWidth={1.5} />
      ))}
    </svg>
  )
}

export function monthlyCSV(months: MonthSummary[]): string {
  const head = ['', ...months.map((m) => shortMonth(m.start, true))]
  const row = (label: string, f: (m: MonthSummary) => number) => [label, ...months.map((m) => csvAmount(f(m)))]
  return toCSV([
    head,
    row(ui.reports.rowIncome, (m) => m.summary.income),
    row(ui.reports.rowExpenses, (m) => -m.summary.expenses),
    row(ui.reports.rowPutAside, (m) => m.summary.put_aside),
    row(ui.reports.rowInvested, (m) => m.summary.invested),
    row(ui.reports.rowInvestmentFees, (m) => m.summary.investment_fees),
    row(ui.reports.rowLeftOver, (m) => m.summary.left_over),
  ])
}

/** The months of the table (monthShown). */
export function shownMonths(months: MonthSummary[], now: string): MonthSummary[] {
  const s = (m: MonthSummary) => m.summary
  return months.filter((m) => monthShown(m.start, now, [s(m).income, s(m).expenses, s(m).invested, s(m).investment_fees].some((v) => v !== 0)))
}

export function MonthlyTab({ period, onCSV }: { period: Period; onCSV: (csv: (() => string) | null) => void }) {
  const q = useSummaryMonths(period)
  const data = q.data
  useEffect(() => {
    if (!data) return
    onCSV(() => monthlyCSV(shownMonths(data.months, today())))
    return () => onCSV(null)
  }, [data, onCSV])
  if (q.isError) return <LoadError error={q.error} className="card" />
  if (!data) return null
  const s = data.summary
  const months = shownMonths(data.months, today())
  const line = (label: string, f: (m: MonthSummary) => number, total: number, cls = '') => (
    <tr className={cls}>
      <td>{label}</td>
      {months.map((m) => (
        <td key={m.start} className={`num ${f(m) < 0 ? 'down' : ''}`}>
          {formatCents(f(m))}
        </td>
      ))}
      <td className={`num total-col ${total < 0 ? 'down' : ''}`}>{formatCents(total)}</td>
    </tr>
  )
  return (
    <>
      <SummaryCards s={s} />
      <div className="card">
        <div className="card-hd">
          <h2>{ui.reports.monthByMonth}</h2>
          <span className="legend-row">
            <span><i style={{ background: COLORS.income }} />{ui.reports.legendIncome}</span>
            <span><i style={{ background: COLORS.expenses }} />{ui.reports.legendExpenses}</span>
            <span><i style={{ background: COLORS.invested }} />{ui.reports.legendInvested}</span>
            <span><i className="round" style={{ background: COLORS.left }} />{ui.reports.legendLeftOver}</span>
          </span>
        </div>
        <MonthlyChart months={months} />
      </div>
      <div className="card rep-table-card">
        <table className="rep-table">
          <thead>
            <tr>
              <th />
              {months.map((m) => (
                <th key={m.start}>{shortMonth(m.start)}</th>
              ))}
              <th className="total-col">{ui.reports.total}</th>
            </tr>
          </thead>
          <tbody>
            {line(ui.reports.rowIncome, (m) => m.summary.income, s.income, 'strong-first')}
            {line(ui.reports.rowExpenses, (m) => -m.summary.expenses, -s.expenses, 'strong-first')}
            {line(ui.reports.rowPutAside, (m) => m.summary.put_aside, s.put_aside, 'strong-first')}
            {line(ui.reports.rowInvested, (m) => m.summary.invested, s.invested, 'child')}
            {line(ui.reports.rowInvestmentFees, (m) => m.summary.investment_fees, s.investment_fees, 'child')}
            {line(ui.reports.rowLeftOver, (m) => m.summary.left_over, s.left_over, 'strong-first')}
          </tbody>
        </table>
      </div>
    </>
  )
}
