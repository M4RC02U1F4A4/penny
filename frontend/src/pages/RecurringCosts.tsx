import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { get } from '../api/client'
import type { Account, Category, Series } from '../api/types'
import { categoryColor } from '../components/CategoryPill'
import { ui } from '../i18n'
import { formatBP, formatCents } from '../lib/money'
import { recurringSummary, type SeriesCost } from '../lib/recurringCosts'
import { seriesTitle } from './RecurringPage'

const useRecurringCosts = () =>
  useQuery({ queryKey: ['recurring', 'costs'], queryFn: () => get<{ items: SeriesCost[] }>('/recurring/costs').then((r) => r.items) })

/** "Quanto costano le ricorrenze" at the top of Ricorrenze (frame 44,
 * issue #139): a year of the active series, or a month of it. */
export function RecurringCostsCard({ series, accounts, categories, onOpen }: {
  series: Series[]
  accounts: Account[]
  categories: Category[]
  onOpen: (s: Series) => void
}) {
  const costs = useRecurringCosts().data
  const [perMonth, setPerMonth] = useState(false)
  if (!costs) return null
  const top = (id: string | null) => {
    const c = categories.find((x) => x.id === id)
    return c ? c.parent_id ?? c.id : null
  }
  const r = recurringSummary(series, costs, top, (id) => accounts.find((a) => a.id === id)?.kind === 'investment')
  if (r.count === 0) return null
  const k = (v: number) => (perMonth ? Math.round(v / 12) : v)
  const max = Math.max(1, ...r.byCategory.map((c) => c.total))
  return (
    <div className="card rc-costs">
      <div className="rc-costs-hd">
        <h2>{ui.recurring.costs.title}</h2>
        <div className="seg" role="group">
          <button type="button" aria-pressed={!perMonth} onClick={() => setPerMonth(false)}>{ui.recurring.costs.perYear}</button>
          <button type="button" aria-pressed={perMonth} onClick={() => setPerMonth(true)}>{ui.recurring.costs.perMonth}</button>
        </div>
      </div>
      <div className="rc-costs-grid">
        <div>
          <div className="muted small-l">{ui.recurring.costs.expenses}</div>
          <div className="big">{formatCents(k(r.expenses), { currency: true })}</div>
          <div className="muted small-l">
            <span className="num">{formatCents(perMonth ? r.expenses : r.monthly, { currency: true })}</span>{' '}
            {perMonth ? ui.recurring.costs.inYear : ui.recurring.costs.inMonth} · {ui.recurring.costs.active(r.count)}
          </div>
          <div className="rc-costs-kv">
            <div><span className="muted">{ui.recurring.costs.income}</span><span className="num up">{formatCents(k(r.income), { sign: true })}</span></div>
            <div><span className="muted">{ui.recurring.costs.invested}</span><span className="num">{formatCents(k(r.invested))}</span></div>
            {r.income > 0 && (
              <div><span className="muted">{ui.recurring.costs.weight}</span><span className="num">{formatBP(Math.round((r.expenses / r.income) * 10000))}</span></div>
            )}
          </div>
        </div>
        <div>
          <h3>{ui.recurring.costs.byCategory}</h3>
          {r.byCategory.map((c) => {
            const cat = categories.find((x) => x.id === c.categoryId)
            return (
              <div key={c.categoryId ?? 'none'} className="rc-costs-cat">
                <span>{cat?.name ?? ui.tx.uncategorised}</span>
                <div className="b"><i style={{ width: `${(c.total / max) * 100}%`, background: cat ? categoryColor(cat, categories) : '#94a3b8' }} /></div>
                <span className="num">{formatCents(k(c.total))}</span>
              </div>
            )
          })}
        </div>
        <div>
          <h3>{ui.recurring.costs.dearest}</h3>
          {r.dearest.map((d) => {
            const s = series.find((x) => x.id === d.seriesId)!
            return (
              <button type="button" key={d.seriesId} className="rc-costs-it" onClick={() => onOpen(s)}>
                <span className="n">{seriesTitle(s, accounts)}</span>
                <span className="num muted">{perMonth ? ui.recurring.costs.year(formatCents(d.yearly)) : ui.recurring.costs.month(formatCents(d.monthly))}</span>
                <span className="num">{perMonth ? ui.recurring.costs.month(formatCents(d.monthly)) : ui.recurring.costs.year(formatCents(d.yearly))}</span>
              </button>
            )
          })}
        </div>
      </div>
      <div className="faint small rc-costs-note">{ui.recurring.costs.note}</div>
    </div>
  )
}
