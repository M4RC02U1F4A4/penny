import type { Summary } from '../../api/types'
import { ui } from '../../i18n'
import { formatBP, formatCents } from '../../lib/money'

/** The four cards on top of Flusso di cassa and Andamento mensile: income,
 * expenses, invested, left over. */
export function SummaryCards({ s }: { s: Summary }) {
  return (
    <div className="rep-cards">
      <div className="card">
        <div className="lbl">{ui.reports.income}</div>
        <div className="big num">{formatCents(s.income, { currency: true })}</div>
      </div>
      <div className="card">
        <div className="lbl">{ui.reports.expenses}</div>
        <div className="big num">{formatCents(s.expenses, { currency: true })}</div>
      </div>
      <div className="card">
        <div className="lbl">{ui.reports.invested}</div>
        <div className="big num teal">{formatCents(s.invested, { currency: true })}</div>
        {s.investment_fees > 0 && <div className="small muted num">{ui.reports.plusInvestmentFees(formatCents(s.investment_fees, { currency: true }))}</div>}
      </div>
      <div className="card">
        <div className="lbl">{ui.reports.leftOver}</div>
        <div className={`big num ${s.left_over >= 0 ? 'up' : 'down'}`}>
          {formatCents(s.left_over, { currency: true })} <span className="pct">{formatBP(s.left_over_bp).replace(',0%', '%')}</span>
        </div>
      </div>
    </div>
  )
}
