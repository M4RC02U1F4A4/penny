import { Fragment, useEffect, useState, type CSSProperties } from 'react'
import { LoadError } from '../../components/LoadError'
import { Zap } from 'lucide-react'
import { useCategories, useCategoryReport } from '../../api/queries'
import type { Category, CategoryRow } from '../../api/types'
import { categoryColor } from '../../components/CategoryPill'
import { it } from '../../i18n/it'
import { csvAmount, toCSV } from '../../lib/csv'
import { addMonths, shortMonth, startOfMonth, today } from '../../lib/dates'
import { formatCents } from '../../lib/money'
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
  const byId = new Map(rows.map((r) => [r.category_id ?? '', r]))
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
    const label = cat?.name ?? it.tx.uncategorised
    const kids = rows.filter((k) => k.parent_id === r.category_id && r.category_id)
    const out = r.net >= 0 ? income : expenses
    out.push({ key: r.category_id ?? 'none', label, color: cat ? categoryColor(cat, categories) : '#9e9e9e', system: !!cat?.system_key, child: false, buckets: buckets(r), total: r.net })
    if (kids.length > 0) {
      for (const k of [...kids].sort((a, b) => Math.abs(b.net) - Math.abs(a.net))) {
        out.push({ key: k.category_id!, label: categories.find((c) => c.id === k.category_id)?.name ?? '', child: true, buckets: buckets(k), total: k.net })
      }
      if (r.own !== 0) out.push({ key: 'own:' + r.category_id, label: it.reports.nodes.other(label), child: true, buckets: buckets(r, true), total: r.own })
    }
  }
  void byId
  const sum = (list: Row[]) => starts.map((_, i) => list.filter((r) => !r.child).reduce((s, r) => s + r.buckets[i]!, 0))
  return { income, expenses, incomeTotals: sum(income), expenseTotals: sum(expenses) }
}

/** The months of the table: those up to today, and any later one with
 * movements, so the columns always add up to the totals (which are the
 * whole period's). */
export function monthStarts(p: Period, rows: CategoryRow[], now = today()): string[] {
  const out: string[] = []
  for (let d = startOfMonth(p.from); d <= p.to; d = addMonths(d, 1)) {
    if (d <= now || rows.some((r) => r.buckets.some((b) => b.start === d && b.net !== 0))) out.push(d)
  }
  return out.length ? out : [startOfMonth(p.from)]
}

export function categoryCSV(t: ReturnType<typeof categoryTable>, starts: string[]): string {
  const head = [it.reports.category, ...starts.map((s) => shortMonth(s, true)), it.reports.total]
  const line = (r: Row) => [(r.child ? '  ' : '') + r.label, ...r.buckets.map(csvAmount), csvAmount(r.total)]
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
  const cell = (v: number, strong = false) => <td className={`num ${strong ? 'strong' : ''}`}>{v === 0 ? '—' : formatCents(v)}</td>
  const section = (title: string, list: Row[], totals: number[], totalLabel: string, tone: string) => (
    <>
      <tr className="sec-row">
        <td colSpan={cols.length + 2}>{title}</td>
      </tr>
      {list.map((r) => (
        <tr key={r.key} className={r.child ? 'child' : ''}>
          <td className="cat-cell">
            {!r.child && <i className="cat-dot" style={{ '--c': r.color } as CSSProperties} />}
            {r.label}
            {r.system && (
              <span className="tag system">
                <Zap />
                {it.categories.automatic}
              </span>
            )}
          </td>
          {cols.map((_, i) => (
            <Fragment key={i}>{cell(r.buckets[i]!)}</Fragment>
          ))}
          <td className="num strong total-col">{formatCents(r.total)}</td>
        </tr>
      ))}
      <tr className={`sum-row ${tone}`}>
        <td>{totalLabel}</td>
        {cols.map((_, i) => (
          <td key={i} className="num">
            {formatCents(totals[i]!)}
          </td>
        ))}
        <td className="num total-col">{formatCents(totals.reduce((a, b) => a + b, 0))}</td>
      </tr>
    </>
  )
  if (reportQ.isError) return <LoadError error={reportQ.error} className="card" />
  return (
    <>
      <div className="seg rep-sub" role="group">
        <button type="button" aria-pressed={byMonth} onClick={() => setByMonth(true)}>
          {it.reports.byMonth}
        </button>
        <button type="button" aria-pressed={!byMonth} onClick={() => setByMonth(false)}>
          {it.reports.totalsOnly}
        </button>
      </div>
      <div className="card rep-table-card">
        <table className="rep-table">
          <thead>
            <tr>
              <th>{it.reports.category}</th>
              {cols.map((s) => (
                <th key={s}>{shortMonth(s)}</th>
              ))}
              <th className="total-col">{it.reports.total}</th>
            </tr>
          </thead>
          <tbody>
            {section(it.reports.incomeSection, t.income, t.incomeTotals, it.reports.totalIncome, 'up')}
            {section(it.reports.expenseSection, t.expenses, t.expenseTotals, it.reports.totalExpenses, '')}
          </tbody>
        </table>
      </div>
      <p className="faint small">{it.reports.categoryNote}</p>
    </>
  )
}
