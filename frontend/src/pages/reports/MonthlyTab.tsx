import { useEffect } from 'react'
import { LoadError } from '../../components/LoadError'
import { useSummaryMonths, type Period } from '../../api/queries'
import type { MonthSummary } from '../../api/types'
import { it } from '../../i18n/it'
import { csvAmount, toCSV } from '../../lib/csv'
import { shortMonth, today } from '../../lib/dates'
import { formatBP, formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'

const COLORS = { income: 'var(--green)', expenses: 'var(--p)', invested: '#0d9488', left: 'var(--blue)' }

/** What went into investments in a month: the money invested and the
 * management costs. */
const intoInvestments = (m: MonthSummary) => m.summary.invested + m.summary.investment_fees

/** Grouped bars per month (income, expenses, investments) and a line of what
 * was left on the accounts (frame 16). */
function MonthlyChart({ months }: { months: MonthSummary[] }) {
  const hidden = usePrivate()
  const W = 1000
  const H = 220
  const left = 44
  const top = 10
  const bottom = 24
  const values = months.flatMap((m) => [m.summary.income, m.summary.expenses, Math.abs(intoInvestments(m)), m.summary.left_over])
  const hi = Math.max(1, ...values)
  const lo = Math.min(0, ...months.map((m) => m.summary.left_over))
  const step = Math.pow(10, Math.floor(Math.log10(hi))) * (hi / Math.pow(10, Math.floor(Math.log10(hi))) > 5 ? 2 : 1)
  const max = Math.ceil(hi / step) * step
  const min = Math.floor(lo / step) * step
  const y = (v: number) => top + ((max - v) / (max - min)) * (H - top - bottom)
  const slot = (W - left) / Math.max(1, months.length)
  const bw = Math.min(18, slot / 5)
  const ticks: number[] = []
  for (let v = min; v <= max; v += step) ticks.push(v)
  const linePts = months.map((m, i) => `${left + slot * i + slot / 2},${y(m.summary.left_over)}`)
  return (
    <svg viewBox={`0 0 ${W} ${H}`} width="100%" className="monthly-chart" role="img">
      {ticks.map((t) => (
        <g key={t}>
          <line x1={left} x2={W} y1={y(t)} y2={y(t)} stroke="var(--inset)" />
          <text x={left - 8} y={y(t) + 4} textAnchor="end" className="axis">
            {formatCents(t).replace(/,00$/, '')}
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
              <rect key={j} x={cx - 1.5 * bw - 3 + j * (bw + 3)} y={y(v)} width={bw} height={Math.max(0, y(0) - y(v))} fill={c} rx={2}>
                {!hidden && <title>{formatCents(v)}</title>}
              </rect>
            ))}
            <text x={cx} y={H - 6} textAnchor="middle" className="axis">
              {shortMonth(m.start)}
            </text>
          </g>
        )
      })}
      <polyline points={linePts.join(' ')} fill="none" stroke={COLORS.left} strokeWidth={1.5} />
      {months.map((m, i) => (
        <circle key={m.start} cx={left + slot * i + slot / 2} cy={y(m.summary.left_over)} r={3.5} fill={COLORS.left} stroke="var(--container)" strokeWidth={1.5} />
      ))}
    </svg>
  )
}

export function monthlyCSV(months: MonthSummary[]): string {
  const head = ['', ...months.map((m) => shortMonth(m.start, true))]
  const row = (label: string, f: (m: MonthSummary) => number) => [label, ...months.map((m) => csvAmount(f(m)))]
  return toCSV([
    head,
    row(it.reports.rowIncome, (m) => m.summary.income),
    row(it.reports.rowExpenses, (m) => -m.summary.expenses),
    row(it.reports.rowPutAside, (m) => m.summary.put_aside),
    row(it.reports.rowInvested, (m) => m.summary.invested),
    row(it.reports.rowInvestmentFees, (m) => m.summary.investment_fees),
    row(it.reports.rowLeftOver, (m) => m.summary.left_over),
  ])
}

/** The months shown: those up to today, and any later one with movements,
 * so the columns always add up to the totals (the whole period's). */
export function shownMonths(months: MonthSummary[], now: string): MonthSummary[] {
  const s = (m: MonthSummary) => m.summary
  return months.filter((m) => m.start <= now || [s(m).income, s(m).expenses, s(m).invested, s(m).investment_fees].some((v) => v !== 0))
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
        <td key={m.start} className="num">
          {formatCents(f(m))}
        </td>
      ))}
      <td className="num total-col">{formatCents(total)}</td>
    </tr>
  )
  return (
    <>
      <div className="rep-cards">
        <div className="card">
          <div className="lbl">{it.reports.income}</div>
          <div className="big num">{formatCents(s.income, { currency: true })}</div>
        </div>
        <div className="card">
          <div className="lbl">{it.reports.expenses}</div>
          <div className="big num">{formatCents(s.expenses, { currency: true })}</div>
        </div>
        <div className="card">
          <div className="lbl">{it.reports.invested}</div>
          <div className="big num teal">{formatCents(s.invested, { currency: true })}</div>
          {s.investment_fees > 0 && <div className="small muted num">{it.reports.plusInvestmentFees(formatCents(s.investment_fees, { currency: true }))}</div>}
        </div>
        <div className="card">
          <div className="lbl">{it.reports.leftOver}</div>
          <div className={`big num ${s.left_over >= 0 ? 'up' : 'down'}`}>
            {formatCents(s.left_over, { currency: true })} <span className="pct">{formatBP(s.left_over_bp).replace(',0%', '%')}</span>
          </div>
        </div>
      </div>
      <div className="card">
        <div className="card-hd">
          <h2>{it.reports.monthByMonth}</h2>
          <span className="legend-row">
            <span><i style={{ background: COLORS.income }} />{it.reports.legendIncome}</span>
            <span><i style={{ background: COLORS.expenses }} />{it.reports.legendExpenses}</span>
            <span><i style={{ background: COLORS.invested }} />{it.reports.legendInvested}</span>
            <span><i className="round" style={{ background: COLORS.left }} />{it.reports.legendLeftOver}</span>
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
              <th className="total-col">{it.reports.total}</th>
            </tr>
          </thead>
          <tbody>
            {line(it.reports.rowIncome, (m) => m.summary.income, s.income, 'strong-first')}
            {line(it.reports.rowExpenses, (m) => -m.summary.expenses, -s.expenses, 'strong-first')}
            {line(it.reports.rowPutAside, (m) => m.summary.put_aside, s.put_aside, 'strong-first')}
            {line(it.reports.rowInvested, (m) => m.summary.invested, s.invested, 'child')}
            {line(it.reports.rowInvestmentFees, (m) => m.summary.investment_fees, s.investment_fees, 'child')}
            {line(it.reports.rowLeftOver, (m) => m.summary.left_over, s.left_over, 'strong-first')}
          </tbody>
        </table>
      </div>
    </>
  )
}
