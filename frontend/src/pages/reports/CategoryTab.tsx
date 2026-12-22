import { Fragment, useEffect, useState, type CSSProperties } from 'react'
import { LoadError } from '../../components/LoadError'
import { Zap } from 'lucide-react'
import { useCategories, useCategoryReport, useSummaryMonths } from '../../api/queries'
import type { Category, CategoryRow, MonthSummary } from '../../api/types'
import { categoryColor } from '../../components/CategoryPill'
import { ui } from '../../i18n'
import { csvAmount, defuse, toCSV } from '../../lib/csv'
import { addMonths, shortMonth, startOfMonth, today } from '../../lib/dates'
import { formatCents } from '../../lib/money'
import { monthShown } from '../../lib/reports'
import type { Period } from '../../api/queries'

export interface Row {
  key: string
  label: string
  color?: string
  system?: boolean
  child: boolean
  buckets: number[]
  total: number
}

/** The table of frame 15: income categories, then expense ones with their
 * subcategories (and a parent's own movements as "Altro …"), by month. */
export function categoryTable(rows: CategoryRow[], categories: Category[], starts: string[]) {
  const buckets = (r: CategoryRow, own = false) =>
    starts.map((s) => {
      const b = r.buckets.find((x) => x.start === s)?.net ?? 0
      if (!own) return b
      const kids = rows.filter((k) => k.parent_id === r.category_id)
      return b - kids.reduce((sum, k) => sum + (k.buckets.find((x) => x.start === s)?.net ?? 0), 0)
    })
  const income: Row[] = []
  const expenses: Row[] = []
  const tops = rows.filter((r) => !r.parent_id)
  const ordered = [...tops].sort((a, b) => Math.abs(b.net) - Math.abs(a.net))
  for (const r of ordered) {
    const cat = categories.find((c) => c.id === r.category_id)
    const label = cat?.name ?? ui.tx.uncategorised
    const kids = rows.filter((k) => k.parent_id === r.category_id && r.category_id)
    const out = r.net >= 0 ? income : expenses
    out.push({ key: r.category_id ?? 'none', label, color: cat ? categoryColor(cat, categories) : '#9e9e9e', system: !!cat?.system_key, child: false, buckets: buckets(r), total: r.net })
    if (kids.length > 0) {
      for (const k of [...kids].sort((a, b) => Math.abs(b.net) - Math.abs(a.net))) {
        out.push({ key: k.category_id!, label: categories.find((c) => c.id === k.category_id)?.name ?? '', child: true, buckets: buckets(k), total: k.net })
      }
      if (r.own !== 0) out.push({ key: 'own:' + r.category_id, label: ui.reports.nodes.other(label), child: true, buckets: buckets(r, true), total: r.own })
    }
  }
  const sum = (list: Row[]) => starts.map((_, i) => list.filter((r) => !r.child).reduce((s, r) => s + r.buckets[i]!, 0))
  return { income, expenses, incomeTotals: sum(income), expenseTotals: sum(expenses) }
}

/** The «Saldo» block under income and expenses (D3, issue #171): what was
 * put aside, its parts invested and paid in fees, and what was left on the
 * accounts, month by month, from the summary of the same period. */
export function balanceRows(months: MonthSummary[], starts: string[]) {
  const of = (f: (m: MonthSummary) => number) => {
    const buckets = starts.map((st) => {
      const m = months.find((x) => x.start === st)
      return m ? f(m) : 0
    })
    return { buckets, total: buckets.reduce((a, b) => a + b, 0) }
  }
  return [
    { key: 'put-aside', label: ui.reports.rowPutAside, child: false, ...of((m) => m.summary.put_aside) },
    { key: 'invested', label: ui.reports.rowInvested, child: true, ...of((m) => m.summary.invested) },
    { key: 'fees', label: ui.reports.rowInvestmentFees, child: true, ...of((m) => m.summary.investment_fees) },
    { key: 'left-over', label: ui.reports.rowLeftOver, child: false, ...of((m) => m.summary.left_over) },
  ]
}

/** How strongly to shade an amount: its share of the largest one in the
 * table, from 0 to 1 (D3, issue #171). */
export function heat(value: number, max: number): number {
  if (max <= 0 || value === 0) return 0
  return Math.min(1, Math.abs(value) / max)
}

/** The months of the table (monthShown), or the first one when none is. */
export function monthStarts(p: Period, rows: CategoryRow[], now = today()): string[] {
  const out: string[] = []
  for (let d = startOfMonth(p.from); d <= p.to; d = addMonths(d, 1)) {
    if (monthShown(d, now, rows.some((r) => r.buckets.some((b) => b.start === d && b.net !== 0)))) out.push(d)
  }
  return out.length ? out : [startOfMonth(p.from)]
}

export function categoryCSV(t: ReturnType<typeof categoryTable>, starts: string[]): string {
  const head = [ui.reports.category, ...starts.map((s) => shortMonth(s, true)), ui.reports.total]
  // The formula guard goes on the name, before the indent hides it.
  const line = (r: Row) => [(r.child ? '  ' : '') + defuse(r.label), ...r.buckets.map(csvAmount), csvAmount(r.total)]
  return toCSV([head, ...t.income.map(line), ...t.expenses.map(line)])
}

export function CategoryTab({ period, onCSV }: { period: Period; onCSV: (csv: (() => string) | null) => void }) {
  const [byMonth, setByMonth] = useState(true)
  const reportQ = useCategoryReport(period, 'month')
  const report = reportQ.data
  const categoryList = useCategories().data
  const rows = report ?? []
  const categories = categoryList ?? []
  const starts = monthStarts(period, rows)
  const t = categoryTable(rows, categories, starts)
  const { from, to } = period
  useEffect(() => {
    if (!report || !categoryList) return
    const s = monthStarts({ from, to }, report)
    onCSV(() => categoryCSV(categoryTable(report, categoryList, s), s))
    return () => onCSV(null)
  }, [report, categoryList, from, to, onCSV])
  const cols = byMonth ? starts : []
  const monthsQ = useSummaryMonths(period)
  const balance = balanceRows(monthsQ.data?.months ?? [], starts)
  // The expense cells of the top categories are shaded by size.
  const hottest = Math.max(0, ...t.expenses.filter((r) => !r.child).flatMap((r) => r.buckets.map(Math.abs)))
  const cell = (v: number, shade = false) => (
    <td className={`num ${v < 0 ? 'down' : ''} ${shade && v !== 0 ? 'heat' : ''}`} style={shade && v !== 0 ? ({ '--k': heat(v, hottest).toFixed(2) } as CSSProperties) : undefined}>
      {v === 0 ? '—' : formatCents(v)}
    </td>
  )
  const section = (title: string, list: Row[], totals: number[], totalLabel: string, tone: string, shade = false) => (
    <>
      <tr className="sec-row">
        <td colSpan={cols.length + 2}>{title}</td>
      </tr>
      {list.map((r) => (
        <tr key={r.key} className={r.child ? 'child' : ''}>
          <td>
            <span className="cat-cell">
              {!r.child && <i className="cat-dot" style={{ '--c': r.color } as CSSProperties} />}
              {r.label}
              {r.system && (
                <span className="tag system" title={ui.categories.automatic}>
                  <Zap />
                  {ui.categories.automatic}
                </span>
              )}
            </span>
          </td>
          {cols.map((_, i) => (
            <Fragment key={i}>{cell(r.buckets[i]!, shade && !r.child)}</Fragment>
          ))}
          <td className={`num strong total-col ${r.total < 0 ? 'down' : ''}`}>{formatCents(r.total)}</td>
        </tr>
      ))}
      <tr className={`sum-row ${tone}`}>
        <td>{totalLabel}</td>
        {cols.map((_, i) => (
          <td key={i} className={`num ${totals[i]! < 0 ? 'down' : ''}`}>
            {formatCents(totals[i]!)}
          </td>
        ))}
        <td className={`num total-col ${totals.reduce((a, b) => a + b, 0) < 0 ? 'down' : ''}`}>{formatCents(totals.reduce((a, b) => a + b, 0))}</td>
      </tr>
    </>
  )
  if (reportQ.isError) return <LoadError error={reportQ.error} className="card" />
  return (
    <>
      <div className="seg rep-sub" role="group">
        <button type="button" aria-pressed={byMonth} onClick={() => setByMonth(true)}>
          {ui.reports.byMonth}
        </button>
        <button type="button" aria-pressed={!byMonth} onClick={() => setByMonth(false)}>
          {ui.reports.totalsOnly}
        </button>
      </div>
      <div className="card rep-table-card">
        <table className="rep-table">
          <thead>
            <tr>
              <th>{ui.reports.category}</th>
              {cols.map((s) => (
                <th key={s}>{shortMonth(s)}</th>
              ))}
              <th className="total-col">{ui.reports.total}</th>
            </tr>
          </thead>
          <tbody>
            {section(ui.reports.incomeSection, t.income, t.incomeTotals, ui.reports.totalIncome, 'up')}
            {section(ui.reports.expenseSection, t.expenses, t.expenseTotals, ui.reports.totalExpenses, '', true)}
            {monthsQ.data && (
              <>
                <tr className="sec-row">
                  <td colSpan={cols.length + 2}>{ui.reports.balanceSection}</td>
                </tr>
                {balance.map((r) => (
                  <tr key={r.key} className={r.key === 'left-over' ? 'sum-row up' : r.child ? 'child' : 'strong-first'}>
                    <td>{r.label}</td>
                    {cols.map((_, i) => (
                      <Fragment key={i}>{cell(r.buckets[i]!)}</Fragment>
                    ))}
                    <td className={`num strong total-col ${r.total < 0 ? 'down' : ''}`}>{formatCents(r.total)}</td>
                  </tr>
                ))}
              </>
            )}
          </tbody>
        </table>
      </div>
      <p className="faint small">{ui.reports.categoryNote}</p>
    </>
  )
}
