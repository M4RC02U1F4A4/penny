import { useState } from 'react'
import { useCategories, useMerchants, useMovementReport } from '../../api/queries'
import { LoadError } from '../../components/LoadError'
import { PeriodPicker, periodLabel, periodRange, previousPeriod, type PeriodValue } from '../../components/period'
import { ui } from '../../i18n'
import { atSameDay, categoryDeltas, cumulative, paceLine } from '../../lib/analysis'
import { addDays, addMonths, daysBetween, formatDayMonth, startOfMonth } from '../../lib/dates'
import { formatCents } from '../../lib/money'
import { elapsedDays, type ViewProps } from './AnalysisView'

/** A percentage of a change, whole: "9%". */
const pct = (part: number, whole: number) => `${Math.round((Math.abs(part) / whole) * 100)}%`

/** Confronta (canvas frame 56, idea B; issue #180): the period's running
 * total against another period and, for a month, the pace of the average
 * of the 6 months before; then what changed by category. */
export function CompareView({ from, to, filter, period }: ViewProps & { period: PeriodValue | null }) {
  const k = filter.kind
  // Another month or year from the picker; with a budget's own dates, the
  // same number of days just before.
  const [picked, setPicked] = useState<PeriodValue | null>(null)
  const other = period ? (picked && picked.kind === period.kind ? picked : previousPeriod(period)) : null
  const n = daysBetween(from, to) + 1
  const otherRange = other ? periodRange(other) : { from: addDays(from, -n), to: addDays(from, -1) }
  const month = period?.kind === 'month'
  const [withAverage, setWithAverage] = useState(true)
  const avgRange = { from: addMonths(startOfMonth(from), -6), to: addDays(startOfMonth(from), -1) }

  const nowQ = useMovementReport({ from, to }, filter)
  const otherQ = useMovementReport(otherRange, filter)
  const avgQ = useMovementReport(avgRange, filter, month)
  const categories = useCategories().data ?? []
  const merchants = useMerchants().data ?? []
  const error = nowQ.error ?? otherQ.error ?? avgQ.error
  if (error) return <LoadError error={error} className="card" />
  const r = nowQ.data
  const o = otherQ.data
  if (!r || !o) return null
  if (r.total === 0 && o.total === 0 && r.count === 0 && o.count === 0) return <div className="card"><div className="empty">{ui.analysis.nothing}</div></div>

  const label = period ? periodLabel(period) : `${formatDayMonth(from)} – ${formatDayMonth(to)}`
  const otherLabel = other ? periodLabel(other) : ui.analysis.previousDays(n)
  const elapsed = elapsedDays(r)
  const line = cumulative(r.days).slice(0, elapsed)
  const otherLine = cumulative(o.days)
  const average = month && avgQ.data ? Math.round(avgQ.data.total / 6) : null
  const pace = average !== null && withAverage ? paceLine(average, r.days.length) : null
  const paceNow = average !== null ? paceLine(average, r.days.length)[elapsed - 1]! : null
  const sameDay = atSameDay(o.days, elapsed)
  const diff = r.total - sameDay
  const worse = k === 'income' ? diff < 0 : diff > 0

  const points = Math.max(r.days.length, o.days.length)
  const top = Math.max(1, ...line, ...otherLine, ...(pace ?? []))
  const path = (values: number[]) =>
    values.map((v, i) => `${i === 0 ? 'M' : 'L'}${((i / Math.max(1, points - 1)) * 600).toFixed(1)} ${(200 - (Math.max(0, v) / top) * 190).toFixed(1)}`).join(' ')

  const name = (id: string | null) => (id ? categories.find((c) => c.id === id)?.name ?? '—' : ui.tx.uncategorised)
  const deltas = categoryDeltas(r.categories, o.categories)
  const deltaTop = Math.max(1, ...deltas.map((d) => Math.abs(d.diff)))
  const bad = (d: number) => (k === 'income' ? d < 0 : d > 0)

  return (
    <div className="an">
      <div className="tx-filters an-with">
        <span className="muted small">{ui.analysis.with}</span>
        {period && other && <PeriodPicker value={other} onChange={setPicked} monthsOnly={period.kind === 'month'} />}
        {!period && <span className="chip">{otherLabel}</span>}
        {month && (
          <button type="button" className="chip" aria-pressed={withAverage} onClick={() => setWithAverage(!withAverage)}>
            {withAverage ? '✓ ' : ''}
            <span className="d-only">{ui.analysis.average6}</span>
            <span className="m-only">{ui.analysis.average6Short}</span>
          </button>
        )}
      </div>
      <div className="an-row two">
        <div className="card">
          <div className="card-hd">
            <h2>{ui.analysis.cumulative(k)}</h2>
            <span className="an-legend">
              <span>
                <i className="now" /> {label}
              </span>
              <span>
                <i className="other" /> {otherLabel}
              </span>
              {pace && (
                <span>
                  <i className="pace" /> {ui.analysis.average6}
                </span>
              )}
            </span>
          </div>
          <svg className="an-line" viewBox="0 0 600 210" preserveAspectRatio="none" role="img" aria-label={ui.analysis.cumulative(k)}>
            <line x1="0" x2="600" y1="200" y2="200" />
            <line x1="0" x2="600" y1="105" y2="105" />
            {pace && <path d={path(pace)} className="pace" />}
            <path d={path(otherLine)} className="other" />
            <path d={path(line)} className="now" />
          </svg>
          {r.largest && (
            <p className="an-note">
              {ui.analysis.insight(formatDayMonth(r.largest.date), merchants.find((m) => m.id === r.largest!.merchant_id)?.name ?? (r.largest.description || '—'), formatCents(r.largest.amount))}{' '}
              {paceNow !== null && k === 'expenses' && r.total > paceNow ? ui.analysis.without(r.total - r.largest.amount < paceNow) : ''}
            </p>
          )}
        </div>
        <div className="an-stack">
          <div className="an-tile lav">
            <small>{label}</small>
            <b className="num">{formatCents(r.total)}</b>
          </div>
          <div className="an-tile">
            <small>{ui.analysis.sameDay(otherLabel)}</small>
            <b className="num">{formatCents(sameDay)}</b>
            {sameDay > 0 && (
              <span className={worse ? 'down' : 'up'}>
                {formatCents(diff, { sign: true })} · {diff >= 0 ? '+' : '−'}
                {pct(diff, sameDay)}
              </span>
            )}
          </div>
          {average !== null && paceNow !== null && (
            <div className="an-tile ink">
              <small>{ui.analysis.average6Title}</small>
              <b className="num">{formatCents(average)}</b>
              {paceNow > 0 && <span>{ui.analysis.vsAverage(label, pct(r.total - paceNow, paceNow), r.total >= paceNow)}</span>}
            </div>
          )}
        </div>
      </div>
      <div className="card">
        <div className="card-hd">
          <h2>{ui.analysis.changed}</h2>
          <span className="muted small">{ui.analysis.changedNote(label, otherLabel)}</span>
        </div>
        <table className="an-delta">
          <thead>
            <tr>
              <th>{ui.overview.colCategory}</th>
              <th className="num">{label}</th>
              <th className="num d-only">{otherLabel}</th>
              <th className="num">{ui.analysis.difference}</th>
              <th className="d-only" aria-hidden />
            </tr>
          </thead>
          <tbody>
            {deltas.map((d) => (
              <tr key={d.category_id ?? 'none'}>
                <td>{name(d.category_id)}</td>
                <td className="num strong">{d.now ? formatCents(d.now) : '—'}</td>
                <td className="num muted d-only">{d.before ? formatCents(d.before) : '—'}</td>
                <td className={`num ${d.diff === 0 ? '' : bad(d.diff) ? 'down' : 'up'}`}>{d.diff === 0 ? '=' : formatCents(d.diff, { sign: true })}</td>
                <td className="d-only">
                  <span className={`an-dbar ${bad(d.diff) ? 'bad' : 'good'}`}>
                    <i style={{ width: `${(Math.abs(d.diff) / deltaTop) * 50}%`, [d.diff >= 0 ? 'left' : 'right']: '50%' }} />
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

