import { useBudgetHistory, useBudgetSuggestion } from '../api/queries'
import { it } from '../i18n/it'
import { parse, shortMonth } from '../lib/dates'
import { formatCents } from '../lib/money'

/** "In media 412,30 € al mese" with "Usa 410,00" (frame 43 left, issue
 * #138): what the category spent in the last periods. */
export function BudgetSuggestionBox({ category, period, onUse }: { category: string; period: string; onUse: (cents: number) => void }) {
  const s = useBudgetSuggestion(category, period).data
  if (!s) return null
  const top = Math.max(1, ...s.periods.map((p) => p.spent))
  return (
    <div className="bud-sug">
      <b>{it.budget.average(formatCents(s.average), it.budget.per[period]!)}</b>
      {s.suggested > 0 && (
        <button type="button" className="btn bud-sug-use" onClick={() => onUse(s.suggested)}>
          {it.budget.use(formatCents(s.suggested))}
        </button>
      )}
      <small>
        {it.budget.lastPeriods[period]} · {it.budget.range(formatCents(s.min), formatCents(s.max))}
      </small>
      <div className="bud-sug-bars" aria-hidden>
        {s.periods.map((p) => (
          <i key={p.from} style={{ height: `${Math.max(4, Math.round((Math.max(0, p.spent) / top) * 100))}%` }} title={`${p.from}: ${formatCents(p.spent)}`} />
        ))}
      </div>
    </div>
  )
}

/** The label of a period under its bar: "nov", "ott–dic", "2026". */
function barLabel(period: string, from: string, to: string): string {
  if (period === 'year') return String(parse(from).y)
  if (period === 'month') return shortMonth(from)
  return `${shortMonth(from)}–${shortMonth(to)}`
}

/** The last periods of a budget at the top of its edit dialog (frame 43
 * right, issue #138): available dashed, spent filled, red when over. */
export function BudgetHistoryChart({ id, period }: { id: string; period: string }) {
  const items = useBudgetHistory(id).data ?? []
  if (items.length === 0) return null
  const top = Math.max(1, ...items.map((s) => Math.max(s.available, s.spent)))
  const pct = (v: number) => `${Math.max(0, Math.round((v / top) * 100))}%`
  const last = items.slice(-3)
  const spent = items.reduce((n, s) => n + s.spent, 0)
  const available = items.reduce((n, s) => n + s.amount, 0)
  const overIn = items.filter((s) => s.left < 0 && s.status === 'closed').map((s) => barLabel(period, s.from, s.to))
  return (
    <div className="bud-hist-box">
      <div className="bud-hist-leg">
        <span><i className="av" />{it.budget.histAvailable}</span>
        <span><i className="sp" />{it.budget.histSpent}</span>
        <span><i className="sp over" />{it.budget.histOver}</span>
      </div>
      <div className="bud-hist-bars">
        {items.map((s) => (
          <div key={s.from} className="m" title={`${s.from}: ${formatCents(s.spent)} / ${formatCents(s.available)}`}>
            <span className="av" style={{ height: pct(s.available) }} />
            <span className={`sp ${s.left < 0 ? 'over' : ''} ${s.status !== 'closed' ? 'now' : ''}`} style={{ height: pct(s.spent) }} />
          </div>
        ))}
      </div>
      <div className="bud-hist-labels">
        {items.map((s) => (
          <span key={s.from}>{barLabel(period, s.from, s.to)}</span>
        ))}
      </div>
      <div className="bud-hist-tbl">
        <div className="h">
          {it.budget.histCols.map((c) => (
            <span key={c}>{c}</span>
          ))}
        </div>
        {last.map((s) => (
          <div key={s.from}>
            <span>
              {barLabel(period, s.from, s.to)}
              {s.status !== 'closed' && <span className="faint"> · {it.budget.inProgress}</span>}
            </span>
            <span className="num">{formatCents(s.available)}</span>
            <span className={`num ${s.left < 0 ? 'down' : ''}`}>{formatCents(s.spent)}</span>
            <span className={`num ${s.status !== 'closed' ? 'faint' : s.left < 0 ? 'down' : 'up'}`}>
              {s.status !== 'closed' ? '—' : formatCents(s.left, { sign: true })}
            </span>
          </div>
        ))}
      </div>
      <div className="faint small">
        {it.budget.histTotal(formatCents(spent), formatCents(available))}
        {overIn.length > 0 && it.budget.histOverIn(overIn.join(', '))}.
      </div>
    </div>
  )
}
