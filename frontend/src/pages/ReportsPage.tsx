import { useCallback, useState } from 'react'
import { Download } from 'lucide-react'
import { useCashflow, useCategories } from '../api/queries'
import type { Cashflow, Category, SankeyLink, SankeyNode } from '../api/types'
import { categoryColor } from '../components/CategoryPill'
import { PeriodPicker, currentYear, periodLabel, periodRange, usePeriodState } from '../components/period'
import { LoadError } from '../components/LoadError'
import { Sankey, type DrawnNode } from '../components/charts/Sankey'
import { it } from '../i18n/it'
import { csvAmount, csvBlob, toCSV } from '../lib/csv'
import { downloadFile } from '../lib/download'
import { formatBP, formatCents } from '../lib/money'
import { Page } from './panels'
import { usePhone } from '../lib/usePhone'
import { CategoryTab } from './reports/CategoryTab'
import { MonthlyTab } from './reports/MonthlyTab'
import { NetWorthTab } from './reports/NetWorthTab'
import '../styles/reports.css'

type Tab = 'cashflow' | 'categories' | 'monthly' | 'networth'

/** The name and colour of a node of the cash flow. */
export function describeNode(n: SankeyNode, categories: Category[]): { label: string; color: string } {
  const cat = categories.find((c) => c.id === n.category_id)
  const system = (key: string, fallback: string) => {
    const c = categories.find((c) => c.system_key === key)
    return c ? categoryColor(c, categories) : fallback
  }
  switch (n.kind) {
    case 'income_total':
      return { label: it.reports.nodes.income_total, color: '#0f9d58' }
    case 'investments':
      return { label: it.reports.nodes.investments, color: system('investments', '#0d9488') }
    case 'invested':
      return { label: it.reports.nodes.invested, color: '#0d9488' }
    case 'investment_fees':
      return { label: it.reports.nodes.investment_fees, color: system('investment_fees', '#b45309') }
    case 'left_over':
      return { label: it.reports.nodes.left_over, color: '#10a861' }
    case 'from_savings':
      return { label: it.reports.nodes.from_savings, color: '#9e9e9e' }
    case 'from_investments':
      return { label: it.reports.nodes.from_investments, color: '#0d9488' }
  }
  if (n.leaf === 'uncategorised') return { label: it.reports.nodes.uncategorised, color: '#9e9e9e' }
  if (!cat) return { label: '', color: '#9e9e9e' }
  const color = n.kind === 'income_leaf' ? '#10a861' : categoryColor(cat, categories)
  if (n.leaf === 'other_of_parent') return { label: it.reports.nodes.other(cat.name), color }
  return { label: cat.name, color }
}

/**
 * Folds expense groups smaller than a share of the income into one
 * "Altre categorie" node, as frame 5 does, so their labels stay legible.
 * Only the drawing changes: the merged node carries the sum of the groups
 * it replaces, so every node still balances.
 */
export function foldSmallGroups(nodes: DrawnNode[], links: SankeyLink[], share = 0.025): { nodes: DrawnNode[]; links: SankeyLink[] } {
  const total = nodes.find((n) => n.kind === 'income_total')?.value ?? 0
  const small = new Set(nodes.filter((n) => n.kind === 'expense_group' && n.value < total * share).map((n) => n.id))
  if (small.size < 2) return { nodes, links }
  const value = nodes.filter((n) => small.has(n.id)).reduce((s, n) => s + n.value, 0)
  const leaves = new Set(links.filter((l) => small.has(l.source)).map((l) => l.target))
  const other: DrawnNode = { id: 'group:small', kind: 'expense_group', category_id: null, parent_id: null, column: 3, value, label: it.reports.nodes.smallGroups, color: '#9e9e9e' }
  const kept = nodes.filter((n) => !small.has(n.id) && !leaves.has(n.id))
  const at = kept.findIndex((n) => n.column === 3 && n.kind !== 'expense_group')
  kept.splice(at < 0 ? kept.length : at, 0, other)
  const keptLinks = links.filter((l) => !small.has(l.target) && !small.has(l.source))
  keptLinks.push({ source: 'total', target: other.id, value })
  return { nodes: kept, links: keptLinks }
}

/** The phone's two columns (frame 21): income total to its destinations;
 * the sources become chips above the diagram. */
export function phoneSankey(nodes: DrawnNode[], links: SankeyLink[]) {
  const sources = nodes.filter((n) => n.column === 1)
  const kept = nodes.filter((n) => n.column === 2 || n.column === 3).map((n) => ({ ...n, column: n.column - 1 }))
  const ids = new Set(kept.map((n) => n.id))
  return { sources, nodes: kept, links: links.filter((l) => ids.has(l.source) && ids.has(l.target)) }
}

function CashflowView({ data, categories, label }: { data: Cashflow; categories: Category[]; label: string }) {
  const phone = usePhone()
  const all = foldSmallGroups(
    data.nodes.map((n) => ({ ...n, ...describeNode(n, categories) })),
    data.links,
  )
  const small = phone ? phoneSankey(all.nodes, all.links) : null
  const folded = small ?? all
  const nodes = folded.nodes
  const s = data.summary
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
          <h2>{it.reports.cashflowOf(label)}</h2>
          <span className="link">{phone ? it.phone.sankeyHint : it.reports.hover}</span>
        </div>
        {small && (
          <div className="phone-chips">
            {small.sources.map((n) => (
              <span key={n.id} className="tag auto">
                {n.label} {formatCents(n.value)}
              </span>
            ))}
          </div>
        )}
        {nodes.length === 0 ? (
          <div className="empty">{it.overview.nothingYet}</div>
        ) : (
          <Sankey nodes={nodes} links={folded.links} width={phone ? 420 : 1060} height={phone ? 520 : 560} compact={phone} />
        )}
      </div>
    </>
  )
}

export function cashflowCSV(data: Cashflow, categories: Category[]): string {
  const name = (id: string) => {
    const n = data.nodes.find((x) => x.id === id)
    return n ? describeNode(n, categories).label : id
  }
  return toCSV([it.reports.csvHeader, ...data.links.map((l) => [name(l.source), name(l.target), csvAmount(l.value)])])
}

export function ReportsPage() {
  const [tab, setTab] = useState<Tab>('cashflow')
  // The CSV of the tab on screen, set by the tab once its data is there and
  // cleared when it changes or goes, so the button never saves another's.
  const [csv, setCSV] = useState<(() => string) | null>(null)
  const onCSV = useCallback((f: (() => string) | null) => setCSV(() => f), [])
  const [period, setPeriod] = usePeriodState(currentYear)
  const range = periodRange(period)
  const cashflow = useCashflow(range)
  const data = cashflow.data
  const categories = useCategories().data ?? []
  const label = periodLabel(period)
  return (
    <Page
      title={it.nav.reports}
      actions={
        <>
          <button type="button" className="btn" disabled={tab === 'cashflow' ? !data : !csv}
            onClick={() => {
              const text = tab === 'cashflow' ? (data ? cashflowCSV(data, categories) : null) : csv?.()
              if (text) downloadFile(`penny-${tab}-${range.from}-${range.to}.csv`, csvBlob(text))
            }}>
            <Download />
            {it.actions.exportCSV}
          </button>
          <PeriodPicker value={period} onChange={setPeriod} />
        </>
      }
    >
      <div className="rep-tabs">
        <div className="tabs" role="tablist">
          {(Object.keys(it.reports.tabs) as Tab[]).map((t) => (
            <button type="button" role="tab" key={t} aria-selected={tab === t} onClick={() => setTab(t)}>
              {it.reports.tabs[t]}
            </button>
          ))}
        </div>
        <span className="muted small">{tab === 'categories' ? it.reports.netOfRefunds : tab === 'networth' ? '' : it.reports.allAccounts}</span>
      </div>
      {tab === 'cashflow' &&
        (cashflow.isError ? <LoadError error={cashflow.error} className="card" /> : data && <CashflowView data={data} categories={categories} label={label} />)}
      {tab === 'categories' && <CategoryTab period={range} onCSV={onCSV} />}
      {tab === 'monthly' && <MonthlyTab period={range} onCSV={onCSV} />}
      {tab === 'networth' && <NetWorthTab period={range} label={label} onCSV={onCSV} />}
    </Page>
  )
}
