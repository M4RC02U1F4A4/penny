import { type CSSProperties } from 'react'
import { Link } from 'react-router'
import { ArrowLeftRight, Plus, Undo2 } from 'lucide-react'
import { useAccounts, useCategories, useCategoryReport, useFirstOpening, useNetWorth, useSeries, useSummary, useTransactions } from '../api/queries'
import type { Account, Category, CategoryRow, Series, Transaction } from '../api/types'
import { CategoryPill, Tinted, categoryColor } from '../components/CategoryPill'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { PeriodPicker, periodLabel, periodRange, usePeriod } from '../components/period'
import { SearchBox } from '../components/Shell'
import { Page } from './panels'
import { LineChart } from '../components/charts/LineChart'
import { it } from '../i18n/it'
import { accountName } from '../lib/accounts'
import { formatLong, formatShortDay, relativeDay, today } from '../lib/dates'
import { formatBP, formatCents, formatMaybe } from '../lib/money'
import { useTransactionPanel } from './panels'
import { withFeesUnderTransfers } from './TransactionsPage'
import { ChartRangePicker, axisLabels, chartChange, chartWindow, useChartRange } from '../components/ChartRange'
import '../styles/overview.css'

function NetWorthCard() {
  const now = today()
  const [range, setRange] = useChartRange(now)
  const first = useFirstOpening()
  const win = chartWindow(range, now, first)
  const chart = useNetWorth({ from: win.from, to: win.to })
  const points = chart.data ?? []
  // The headline and its change follow the chart's period (issue #108).
  const change = chartChange(range, now, first)
  const base = change.base ?? change.at
  const before = useNetWorth({ from: base, to: base }, undefined, change.base !== null).data?.[0]?.value
  const headline = useNetWorth({ from: change.at, to: change.at })
  const current = headline.data?.[0]?.value
  const delta = before === undefined || current === undefined ? 0 : current - before
  const bp = before ? Math.round((delta / Math.abs(before)) * 10000) : null
  return (
    <div className="card nw">
      <div className="nw-hd">
        <div>
          <div className="lbl">
            {it.overview.netWorth}
            {change.past && ` ${it.chartRange.at(formatLong(change.at))}`}
          </div>
          <div className="big num">{formatMaybe(current, { currency: true })}</div>
          {change.base !== null && before !== undefined && current !== undefined && (
            <div className="nw-delta">
              <span className={`num ${delta >= 0 ? 'up' : 'down'}`}>
                {formatCents(delta, { sign: true, currency: true })} ({formatBP(bp, { sign: true })})
              </span>{' '}
              <span className="muted">{change.label}</span>
            </div>
          )}
        </div>
        <ChartRangePicker value={range} onChange={setRange} now={now} first={first} />
      </div>
      {chart.isError || headline.isError ? (
        <LoadError error={chart.error ?? headline.error} />
      ) : (
        <LineChart points={points} labels={axisLabels(win.from, win.axisTo)} axis={{ from: win.from, to: win.axisTo }} />
      )}
    </div>
  )
}

function MonthCard() {
  const { period } = usePeriod()
  const q = useSummary(periodRange(period))
  const s = q.data
  const max = Math.max(s?.income ?? 0, s?.expenses ?? 0, 1)
  if (q.isError)
    return (
      <div className="card month">
        <div className="lbl">{periodLabel(period)}</div>
        <LoadError error={q.error} />
      </div>
    )
  return (
    <div className="card month">
      <div className="lbl">{periodLabel(period)}</div>
      <div>
        <div className="bar-hd">
          <span>{it.overview.income}</span>
          <span className="num up strong">{formatMaybe(s?.income, { sign: true })}</span>
        </div>
        <div className="track">
          <i style={{ width: `${((s?.income ?? 0) / max) * 100}%`, background: 'var(--green)' }} />
        </div>
      </div>
      <div>
        <div className="bar-hd">
          <span>{it.overview.expensesNet}</span>
          <span className="num strong ink">{formatMaybe(s && -s.expenses)}</span>
        </div>
        <div className="track">
          <i style={{ width: `${((s?.expenses ?? 0) / max) * 100}%`, background: 'var(--p)' }} />
        </div>
      </div>
      <div className="aside">
        <div className="lbl">{it.overview.putAside}</div>
        <div className="big num" style={{ fontSize: 24 }}>
          {formatMaybe(s?.put_aside, { currency: true })} <span className="pct">{formatBP(s?.put_aside_bp).replace(',0%', '%')}</span>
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
  const report = useCategoryReport(periodRange(period))
  const rows = report.data ?? []
  const categories = useCategories().data ?? []
  const leaves = expenseLeaves(rows, categories).slice(0, 6)
  const max = leaves[0]?.value ?? 1
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{it.overview.byCategory}</h2>
        <span className="link">{it.overview.netOfRefunds}</span>
      </div>
      {report.isError ? <LoadError error={report.error} /> : leaves.length === 0 && !report.isLoading && <div className="empty">{it.overview.nothingYet}</div>}
      <div className="bars">
        {leaves.map(({ row, value, category }) => (
          <div
            key={row.category_id}
            className="bar"
            style={{ '--c': categoryColor(category!, categories) } as CSSProperties}
            title={row.in > 0 ? it.overview.spentRefunded(formatCents(-row.out), formatCents(row.in)) : undefined}
          >
            <div className="bar-row">
              <CategoryPill category={category!} all={categories} />
              <span className="num strong">
                {formatCents(value)}
                {row.in > 0 && (
                  <span className="refund" aria-label={it.overview.refunded(formatCents(row.in))}>
                    <Undo2 aria-hidden />
                    {formatCents(row.in)}
                  </span>
                )}
              </span>
            </div>
            <div className="track thin">
              <i style={{ width: `${(value / max) * 100}%`, background: 'var(--c)' }} />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

function seriesTitle(s: Series, accounts: Account[]): string {
  if (s.kind === 'transfer') {
    return `${accountName(accounts, s.account_id)} → ${accountName(accounts, s.to_account_id)}`
  }
  return s.description
}

function RecurringCard() {
  const seriesQ = useSeries()
  const series = seriesQ.data ?? []
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const rows = series
    .flatMap((s) => [
      ...s.pending.map((o) => ({ s, date: o.due_date, pending: true })),
      ...(s.next_due ? [{ s, date: s.next_due, pending: !s.auto_post }] : []),
    ])
    .sort((a, b) => (a.date < b.date ? -1 : 1))
    .slice(0, 6)
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{it.overview.nextRecurring}</h2>
        <Link to="/ricorrenze">{it.actions.allF}</Link>
      </div>
      {seriesQ.isError ? <LoadError error={seriesQ.error} /> : rows.length === 0 && !seriesQ.isLoading && <div className="empty">{it.overview.nothingYet}</div>}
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
    return `${accountName(accounts, t.transfer.from_account_id)} → ${accountName(accounts, t.transfer.to_account_id)}`
  }
  return t.merchant_name || t.description || it.tx.uncategorised
}

function LatestCard() {
  const latest = useTransactions({}, 6)
  const page = latest.data?.pages[0]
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
      {latest.isError ? <LoadError error={latest.error} /> : page?.items.length === 0 && <div className="empty">{it.overview.nothingYet}</div>}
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
