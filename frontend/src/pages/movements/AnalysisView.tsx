import type { CSSProperties } from 'react'
import { useMerchants, useMovementReport, type MovementFilter } from '../../api/queries'
import type { MovementReport } from '../../api/types'
import { LoadError } from '../../components/LoadError'
import { ui } from '../../i18n'
import { highest, mondayOffset } from '../../lib/analysis'
import { formatDayMonth, shortMonth, today } from '../../lib/dates'
import { formatCents } from '../../lib/money'
import '../../styles/analysis.css'

export type AnalysisKind = 'expenses' | 'income'

export interface ViewProps {
  from: string
  to: string
  filter: MovementFilter & { kind: AnalysisKind }
}

/** Days of the period up to today: what an average per day divides by. */
export function elapsedDays(r: MovementReport, now = today()): number {
  return r.days.filter((d) => d.date <= now).length || r.days.length
}

/** A whole-euro label for the size bands: 500 → "5". */
const euros = (cents: number) => String(cents / 100)

/** Analisi (canvas frame 56, idea A; issue #180): tiles, the period day by
 * day, merchants, weekdays, sizes and, for a month, the calendar. */
export function AnalysisView({ from, to, filter }: ViewProps) {
  const q = useMovementReport({ from, to }, filter)
  const merchants = useMerchants().data ?? []
  if (q.isError) return <LoadError error={q.error} className="card" />
  const r = q.data
  if (!r) return null
  if (r.count === 0 && r.total === 0) return <div className="card"><div className="empty">{ui.analysis.nothing}</div></div>
  const k = filter.kind
  const byMonth = r.days.length > 62
  const elapsed = elapsedDays(r)
  const perDay = Math.round(r.total / elapsed)
  const merchantName = (id: string | null) => (id ? merchants.find((m) => m.id === id)?.name ?? '—' : ui.analysis.noMerchant)
  const largestName = r.largest ? (r.largest.merchant_id ? merchantName(r.largest.merchant_id) : r.largest.description || '—') : '—'

  const series = byMonth ? r.months.map((m) => ({ key: m.start, label: shortMonth(m.start).charAt(0).toUpperCase(), title: shortMonth(m.start), value: m.total })) :
    r.days.map((d, i) => ({ key: d.date, label: ([0, 4, 9, 14, 19, 24, 29].includes(i) && r.days.length - 1 - i > 2) || i === r.days.length - 1 ? String(i + 1) : '', title: formatDayMonth(d.date), value: d.total }))
  const hi = highest(series.map((s) => s.value))
  const top = Math.max(1, ...series.map((s) => s.value))
  const elapsedMonths = r.months.filter((m) => m.start <= today()).length || r.months.length
  const avg = byMonth ? Math.round(r.total / elapsedMonths) : perDay

  const firstMerchants = r.merchants.slice(0, 8)
  const merchantTop = Math.max(1, ...firstMerchants.map((m) => m.total))
  const order = [1, 2, 3, 4, 5, 6, 0]
  const weekTop = Math.max(1, ...r.weekdays)
  const sizeTop = Math.max(1, ...r.sizes.map((s) => s.count))
  const sizeLabel = (i: number) => {
    const up = r.sizes[i]!.up_to
    const prev = i > 0 ? r.sizes[i - 1]!.up_to : null
    if (up === null) return ui.analysis.over(euros(prev!))
    return prev === null ? ui.analysis.upTo(euros(up)) : `${euros(prev)}–${euros(up)}`
  }
  const dayTop = Math.max(1, ...r.days.map((d) => d.total))

  return (
    <div className="an">
      <div className="an-tiles">
        <div className="an-tile lav">
          <small>{ui.analysis.total(k)}</small>
          <b className="num">{formatCents(r.total)}</b>
          <span>{ui.analysis.movements(r.count)}</span>
        </div>
        <div className="an-tile">
          <small>{ui.analysis.perDay}</small>
          <b className="num">{formatCents(perDay)}</b>
          <span>{ui.analysis.daysNote(elapsed, r.active_days)}</span>
        </div>
        <div className="an-tile">
          <small>{ui.analysis.largest}</small>
          <b className="num">{r.largest ? formatCents(r.largest.amount) : '—'}</b>
          <span className="an-ell">{r.largest ? `${largestName} · ${formatDayMonth(r.largest.date)}` : ''}</span>
        </div>
        <div className="an-tile ink">
          <small>{ui.analysis.typical(k)}</small>
          <b className="num">{r.median !== null ? formatCents(r.median) : '—'}</b>
          <span>{ui.analysis.typicalNote}</span>
        </div>
      </div>

      <div className="an-row two">
        <div className="card">
          <div className="card-hd">
            <h2>{byMonth ? ui.analysis.byMonth(k) : ui.analysis.byDay(k)}</h2>
            <span className="muted small">{byMonth ? ui.analysis.highestMonth : ui.analysis.highestDay}</span>
          </div>
          <div className="an-bars" style={{ '--avg': `${Math.min(100, (avg / top) * 100)}%` } as CSSProperties}>
            {avg > 0 && (
              <span className="an-avg">
                <em>{ui.analysis.average(formatCents(avg))}</em>
              </span>
            )}
            {series.map((s, i) => (
              <div key={s.key} className="an-bar" title={`${s.title} · ${formatCents(s.value)}`}>
                <i className={i === hi ? 'hi' : ''} style={{ height: `${(Math.max(0, s.value) / top) * 100}%` }} />
              </div>
            ))}
          </div>
          <div className="an-axis">
            {series.map((s) => (
              <span key={s.key}>{s.label}</span>
            ))}
          </div>
        </div>
        <div className="card">
          <div className="card-hd">
            <h2>{ui.analysis.byMerchant}</h2>
            {r.merchants.length > firstMerchants.length && <span className="muted small">{ui.analysis.firstN(firstMerchants.length)}</span>}
          </div>
          <div className="an-merchants">
            {firstMerchants.map((m) => (
              <div key={m.merchant_id ?? 'none'} className="an-mrow">
                <span className="an-ell">{merchantName(m.merchant_id)}</span>
                <span className="an-track">
                  <i style={{ width: `${(Math.max(0, m.total) / merchantTop) * 100}%` }} />
                </span>
                <b className="num">{formatCents(m.total)}</b>
              </div>
            ))}
          </div>
        </div>
      </div>

      <div className={`an-row ${byMonth ? 'two-even' : 'three'}`}>
        <div className="card">
          <div className="card-hd">
            <h2>{ui.analysis.byWeekday}</h2>
            <span className="muted small">{ui.analysis.inPeriod}</span>
          </div>
          <div className="an-cols">
            {order.map((w, i) => (
              <div key={w} className="an-col" title={formatCents(r.weekdays[i]!)}>
                <span className="an-colbar">
                  <i style={{ height: `${(Math.max(0, r.weekdays[i]!) / weekTop) * 100}%` }} />
                </span>
                <small>{ui.dates.weekdaysShort[w]}</small>
              </div>
            ))}
          </div>
        </div>
        <div className="card">
          <div className="card-hd">
            <h2>{ui.analysis.sizes}</h2>
            <span className="muted small">{ui.analysis.sizesNote}</span>
          </div>
          <div className="an-cols">
            {r.sizes.map((s, i) => (
              <div key={i} className="an-col soft" title={String(s.count)}>
                <span className="an-colbar">
                  <i style={{ height: `${(s.count / sizeTop) * 100}%` }} />
                </span>
                <small>{sizeLabel(i)}</small>
              </div>
            ))}
          </div>
        </div>
        {!byMonth && (
          <div className="card">
            <div className="card-hd">
              <h2>{ui.analysis.calendar}</h2>
              <span className="muted small">{ui.analysis.calendarNote}</span>
            </div>
            <div className="an-cal">
              {Array.from({ length: mondayOffset(r.days[0]!.date) }, (_, i) => (
                <span key={`b${i}`} />
              ))}
              {r.days.map((d) => (
                <span
                  key={d.date}
                  className={`an-day ${d.total / dayTop > 0.55 ? 'dark' : ''}`}
                  style={{ '--k': `${Math.round((Math.max(0, d.total) / dayTop) * 85)}%` } as CSSProperties}
                  title={`${formatDayMonth(d.date)} · ${formatCents(d.total)}`}
                >
                  {Number(d.date.slice(8))}
                </span>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
