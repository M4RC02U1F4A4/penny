import { useState, type CSSProperties } from 'react'
import { Link } from 'react-router'
import { ArrowLeftRight, Plus } from 'lucide-react'
import { useAccounts, useCategories, useCategoryReport, useNetWorth, useSeries, useSummary, useTransactions } from '../api/queries'
import type { Account, Category, CategoryRow, Series, Transaction } from '../api/types'
import { CategoryPill, Tinted, categoryColor } from '../components/CategoryPill'
import { Money } from '../components/Money'
import { PeriodPicker, periodLabel, periodRange, usePeriod } from '../components/period'
import { SearchBox } from '../components/Shell'
import { Page } from './panels'
import { LineChart } from '../components/charts/LineChart'
import { it } from '../i18n/it'
import { addMonths, endOfMonth, formatShortDay, relativeDay, shortMonth, startOfMonth, today } from '../lib/dates'
import { formatBP, formatCents } from '../lib/money'
import { useTransactionPanel } from './panels'
import { withFeesUnderTransfers } from './TransactionsPage'
import '../styles/overview.css'

type Range = '1M' | '6M' | '1A' | 'all'

function rangeStart(r: Range, now: string, first?: string): string {
  switch (r) {
    case '1M':
      return addMonths(now, -1)
    case '6M':
      return addMonths(now, -6)
    case '1A':
      return addMonths(startOfMonth(now), -11)
    default:
      return first ?? addMonths(now, -12)
  }
}

/** Five labels along the x axis of the net worth chart. */
function axisLabels(from: string, to: string): string[] {
  const out: string[] = []
  const months = (Number(to.slice(0, 4)) - Number(from.slice(0, 4))) * 12 + Number(to.slice(5, 7)) - Number(from.slice(5, 7))
  for (let i = 0; i < 5; i++) {
    const d = addMonths(from, Math.round((months * i) / 4))
    out.push(i === 0 || i === 4 ? shortMonth(d, true) : shortMonth(d))
  }
  return out
}

function NetWorthCard() {
  const [range, setRange] = useState<Range>('1A')
  const now = today()
  const accounts = useAccounts(true).data
  const first = accounts?.reduce<string | undefined>((m, a) => (!m || a.opening_date < m ? a.opening_date : m), undefined)
  const from = rangeStart(range, now, first)
  const points = useNetWorth({ from, to: now }).data ?? []
  const prevEnd = endOfMonth(addMonths(now, -1))
  const before = useNetWorth({ from: prevEnd, to: prevEnd }).data?.[0]?.value
  const current = points[points.length - 1]?.value ?? 0
  const delta = before === undefined ? 0 : current - before
  const bp = before ? Math.round((delta / Math.abs(before)) * 10000) : null
  return (
    <div className="card nw">
      <div className="nw-hd">
        <div>
          <div className="lbl">{it.overview.netWorth}</div>
          <div className="big num">{formatCents(current, { currency: true })}</div>
          {before !== undefined && (
            <div className="nw-delta">
              <span className={`num ${delta >= 0 ? 'up' : 'down'}`}>
                {formatCents(delta, { sign: true, currency: true })} ({formatBP(bp, { sign: true })})
              </span>{' '}
              <span className="muted">{it.overview.comparedTo(`fine ${monthName(prevEnd)}`)}</span>
            </div>
          )}
        </div>
        <div className="seg" role="group">
          {(['1M', '6M', '1A', 'all'] as Range[]).map((r) => (
            <button type="button" key={r} aria-pressed={r === range} onClick={() => setRange(r)}>
              {it.overview.ranges[r]}
            </button>
          ))}
        </div>
      </div>
      <LineChart points={points} labels={axisLabels(from, now)} />
    </div>
  )
}

function monthName(date: string): string {
  return periodLabel({ kind: 'month', value: date.slice(0, 7) }).split(' ')[0]!.toLowerCase()
}

function MonthCard() {
  const { period } = usePeriod()
  const s = useSummary(periodRange(period)).data
  const max = Math.max(s?.income ?? 0, s?.expenses ?? 0, 1)
  return (
    <div className="card month">
      <div className="lbl">{periodLabel(period)}</div>
      <div>
        <div className="bar-hd">
          <span>{it.overview.income}</span>
          <span className="num up strong">{formatCents(s?.income ?? 0, { sign: true })}</span>
        </div>
        <div className="track">
          <i style={{ width: `${((s?.income ?? 0) / max) * 100}%`, background: 'var(--green)' }} />
        </div>
      </div>
      <div>
        <div className="bar-hd">
          <span>{it.overview.expensesNet}</span>
          <span className="num strong ink">{formatCents(-(s?.expenses ?? 0))}</span>
        </div>
        <div className="track">
          <i style={{ width: `${((s?.expenses ?? 0) / max) * 100}%`, background: 'var(--p)' }} />
        </div>
      </div>
      <div className="aside">
        <div className="lbl">{it.overview.putAside}</div>
        <div className="big num" style={{ fontSize: 24 }}>
          {formatCents(s?.put_aside ?? 0, { currency: true })} <span className="pct">{formatBP(s?.put_aside_bp).replace(',0%', '%')}</span>
        </div>
        {!!s && s.invested + s.investment_fees !== 0 && (
          <div className="small muted">{it.overview.ofWhichInvested(formatCents(s.invested + s.investment_fees, { currency: true }))}</div>
        )}
      </div>
    </div>
  )
}

/** The expense leaves of a period: subcategories, categories without
 * children, and a parent's own spending. */
export function expenseLeaves(rows: CategoryRow[], categories: Category[]) {
  const hasChildren = new Set(categories.filter((c) => c.parent_id).map((c) => c.parent_id))
  return rows
    .filter((r) => r.category_id && (hasChildren.has(r.category_id) ? r.own < 0 : r.net < 0))
    .map((r) => {
      const own = hasChildren.has(r.category_id)
      return { row: r, value: own ? -r.own : -r.net, category: categories.find((c) => c.id === r.category_id) }
    })
    .filter((x) => x.category)
    .sort((a, b) => b.value - a.value)
}

function CategoriesCard() {
  const { period } = usePeriod()
  const rows = useCategoryReport(periodRange(period)).data ?? []
  const categories = useCategories().data ?? []
  const leaves = expenseLeaves(rows, categories).slice(0, 5)
  const max = leaves[0]?.value ?? 1
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{it.overview.byCategory}</h2>
        <span className="link">{it.overview.netOfRefunds}</span>
      </div>
      {leaves.length === 0 && <div className="empty">{it.overview.nothingYet}</div>}
      <div className="bars">
        {leaves.map(({ row, value, category }) => (
          <div key={row.category_id} className="bar" style={{ '--c': categoryColor(category!, categories) } as CSSProperties}>
            <div className="bar-row">
              <CategoryPill category={category!} all={categories} />
              <span className="num strong">{formatCents(value)}</span>
            </div>
            <div className="track thin">
              <i style={{ width: `${(value / max) * 100}%`, background: 'var(--c)' }} />
            </div>
            {row.in > 0 && <div className="refund">{it.overview.spentRefunded(formatCents(-row.out), formatCents(row.in))}</div>}
          </div>
        ))}
      </div>
    </div>
  )
}

function seriesTitle(s: Series, accounts: Account[]): string {
  if (s.kind === 'transfer') {
    const name = (id: string | null) => accounts.find((a) => a.id === id)?.name ?? ''
    return `${name(s.account_id)} → ${name(s.to_account_id)}`
  }
  return s.description
}

function RecurringCard() {
  const series = useSeries().data ?? []
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const rows = series
    .flatMap((s) => [
      ...s.pending.map((o) => ({ s, date: o.due_date, pending: true })),
      ...(s.next_due ? [{ s, date: s.next_due, pending: !s.auto_post }] : []),
    ])
    .sort((a, b) => (a.date < b.date ? -1 : 1))
    .slice(0, 4)
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{it.overview.nextRecurring}</h2>
        <Link to="/ricorrenze">{it.actions.allF}</Link>
      </div>
      {rows.length === 0 && <div className="empty">{it.overview.nothingYet}</div>}
      <div className="list">
        {rows.map(({ s, date, pending }) => {
          const cat = categories.find((c) => c.id === s.category_id)
          const acc = accounts.find((a) => a.id === s.account_id)
          const color = s.kind === 'transfer' ? accounts.find((a) => a.id === s.to_account_id)?.color ?? '#64748b' : cat ? categoryColor(cat, categories) : '#64748b'
          return (
            <div className="row" key={s.id + date}>
              {s.kind === 'transfer' ? (
                <span className="ic" style={{ '--c': color } as CSSProperties}>
                  <ArrowLeftRight />
                </span>
              ) : (
                <Tinted color={color} icon={cat?.icon ?? 'repeat'} />
              )}
              <div className="m">
                <b>{seriesTitle(s, accounts)}</b>
                <small>
                  {formatShortDay(date)} · {s.kind === 'transfer' ? it.overview.transfer : acc?.name}
                </small>
              </div>
              <span className={`tag ${pending ? '' : 'auto'}`}>{pending ? it.overview.toConfirm : it.overview.automatic}</span>
              <Money cents={s.amount} sign={s.amount > 0 && s.kind !== 'transfer'} tone={s.kind === 'transfer' ? 'plain' : 'income'} className="strong" />
            </div>
          )
        })}
      </div>
    </div>
  )
}

export function transactionTitle(t: Transaction, accounts: Account[]): string {
  if (t.leg === 'fee') return it.tx.fee
  if (t.transfer) {
    const name = (id: string) => accounts.find((a) => a.id === id)?.name ?? ''
    return `${name(t.transfer.from_account_id)} → ${name(t.transfer.to_account_id)}`
  }
  return t.merchant_name || t.description || it.tx.uncategorised
}

function LatestCard() {
  const page = useTransactions({}, 4).data?.pages[0]
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const open = useTransactionPanel()
  const now = today()
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{it.overview.latest}</h2>
        <Link to="/movimenti">{it.actions.all}</Link>
      </div>
      {page?.items.length === 0 && <div className="empty">{it.overview.nothingYet}</div>}
      <div className="list">
        {withFeesUnderTransfers(page?.items ?? []).map(({ t }) => {
          const cat = categories.find((c) => c.id === t.category_id)
          // A transfer's fee is a movement of its own, in its category.
          const tr = t.leg === 'fee' ? null : t.transfer
          const toColor = tr ? accounts.find((a) => a.id === tr.to_account_id)?.color : undefined
          return (
            <button type="button" className="row" key={t.id} onClick={() => open(t)}>
              {tr ? (
                <span className="ic" style={{ '--c': toColor ?? '#64748b' } as CSSProperties}>
                  <ArrowLeftRight />
                </span>
              ) : (
                <Tinted color={cat ? categoryColor(cat, categories) : '#94a3b8'} icon={cat?.icon ?? 'tag'} />
              )}
              <div className="m">
                <b>{transactionTitle(t, accounts)}</b>
                <small>
                  {relativeDay(t.date, now)} · {tr ? it.overview.transfer : cat?.name ?? it.tx.uncategorised}
                </small>
              </div>
              <Money cents={tr ? tr.amount : t.amount} sign={!tr && t.amount > 0} tone={tr ? 'plain' : 'income'} className="strong" />
            </button>
          )
        })}
      </div>
    </div>
  )
}

export function OverviewPage() {
  const { period, setPeriod } = usePeriod()
  const open = useTransactionPanel()
  return (
    <Page
      title={it.nav.overview}
      actions={
        <>
          <SearchBox />
          <PeriodPicker value={period} onChange={setPeriod} />
          <button type="button" className="btn dark new-tx" onClick={() => open(null)}>
            <Plus />
            {it.actions.newTransaction}
          </button>
        </>
      }
    >
      <div className="ov-top">
        <NetWorthCard />
        <MonthCard />
      </div>
      <div className="ov-bottom">
        <CategoriesCard />
        <RecurringCard />
        <LatestCard />
      </div>
    </Page>
  )
}
