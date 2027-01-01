import { useEffect, type CSSProperties } from 'react'
import { Link, useNavigate } from 'react-router'
import { ArrowLeftRight, Eye, EyeOff, Plus, Undo2 } from 'lucide-react'
import { useAccounts, useCategories, useCategoryReport, useFirstOpening, useNetWorth, useNetWorthFull, useSeries, useSummary, useSummaryMonths, useTransactions } from '../api/queries'
import type { Account, Transaction } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { OverviewBudgetsCard } from './BudgetPage'
import { PeriodBar, periodLabel, PeriodPicker, periodRange, periodWord, previousPeriod, usePeriod } from '../components/period'
import { Donut } from '../components/charts/Donut'
import { change, expenseGroups, monthlySpent, type ExpenseGroup } from '../lib/expenses'
import { SearchBox } from '../components/Shell'
import { Page, useCustomPanel } from './panels'
import { OverviewOwedCard } from './owed/OwedPage'
import { SeriesPanel } from './RecurringPage'
import { LineChart } from '../components/charts/LineChart'
import { SparkBars, SparkLine } from '../components/charts/Spark'
import { lastSixMonths, rangeToToday, splitNetWorth } from '../lib/overview'
import { groupDays, withFeesUnderTransfers } from '../lib/days'
import { foldLateCashbacks } from '../lib/cashback'
import { ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { movementName } from '../lib/movements'
import { seriesTitle } from '../lib/series'
import { addMonths, formatLong, relativeDay, today } from '../lib/dates'
import { formatBP, formatCents, formatMaybe } from '../lib/money'
import { useTransactionPanel } from './panels'
import { useNetWorthVeil } from '../lib/veil'
import { ChartRangePicker, axisLabels, chartChange, chartWindow, useChartRange } from '../components/ChartRange'
import '../styles/overview.css'
import { OverviewYearStory } from './reports/YearStory'

export function NetWorthCard() {
  const now = today()
  const veil = useNetWorthVeil()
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
  // Liquidità and Investimenti at the headline's date (issue #184).
  const accounts = useAccounts(true).data ?? []
  const values = useNetWorthFull({ from: change.at, to: change.at }).data?.accounts ?? []
  const split = splitNetWorth(accounts, values)
  const cash = Math.max(split.cash, 0)
  const inv = Math.max(split.investments, 0)
  return (
    // The dark block of the D3 overview (issue #171).
    <div className={`card nw hero${veil.veiled ? ' veiled' : ''}`}>
      <div className="nw-hd">
        <div>
          <div className="lbl nw-lbl">
            <span>
              {ui.overview.netWorth}
              {change.past && ` ${ui.chartRange.at(formatLong(change.at))}`}
            </span>
            {/* In the phone app the card starts blurred (issue #197). */}
            {veil.active && (
              <button type="button" className="nw-eye" aria-pressed={!veil.veiled} onClick={veil.toggle}
                aria-label={veil.veiled ? ui.privacy.showNetWorth : ui.privacy.hideNetWorth}>
                {veil.veiled ? <Eye /> : <EyeOff />}
              </button>
            )}
          </div>
          <div className="big num">{formatMaybe(current, { currency: true })}</div>
          {change.base !== null && before !== undefined && current !== undefined && (
            <div className="nw-delta">
              <span className={`nw-tag num ${delta < 0 ? 'neg' : ''}`}>
                {formatCents(delta, { sign: true, currency: true })} · {formatBP(bp, { sign: true })}
              </span>
              <span className="lbl">{change.label}</span>
            </div>
          )}
        </div>
        <div className="nw-side">
          <ChartRangePicker value={range} onChange={setRange} now={now} first={first} />
          {inv > 0 && cash + inv > 0 && (
            <div className="nw-split">
              <div className="nw-split-bar" aria-hidden>
                <i style={{ width: `${(cash / (cash + inv)) * 100}%` }} />
                <i />
              </div>
              <div className="nw-split-row">
                <span className="sw" />
                {ui.nav.cash}
                <b className="num">{formatCents(split.cash)}</b>
              </div>
              <div className="nw-split-row inv">
                <span className="sw" />
                {ui.nav.investmentsGroup}
                <b className="num">{formatCents(split.investments)}</b>
              </div>
            </div>
          )}
        </div>
      </div>
      {chart.isError || headline.isError ? (
        <LoadError error={chart.error ?? headline.error} />
      ) : (
        <LineChart glow hideValues={veil.veiled} points={points} labels={axisLabels(win.from, win.axisTo)} axis={{ from: win.from, to: win.axisTo }} color="#ffffff" areaColor="var(--violet)" />
      )}
    </div>
  )
}

/** A percent change as the month card and the expenses table write it:
 * "+12%", "−6%", "=", or nothing without a previous value. */
function changeText(c: number | null): string {
  if (c === null) return ''
  if (c === 0) return '='
  return `${c > 0 ? '+' : '−'}${Math.abs(c)}%`
}

/** The month card (issue #128): income and expenses, each with its change
 * from the previous period, and what was put aside. */
function MonthCard() {
  const { period } = usePeriod()
  const before = previousPeriod(period)
  const q = useSummary(rangeToToday(period, today()))
  const prev = useSummary(periodRange(before)).data
  const s = q.data
  // The last six months, for the tiles' small charts (issue #184).
  const months = useSummaryMonths(lastSixMonths(period, today())).data?.months ?? []
  if (q.isError)
    return (
      <div className="card month">
        <div className="lbl">{periodLabel(period)}</div>
        <LoadError error={q.error} />
      </div>
    )
  // Three tiles of the D3 overview: income on lilac, expenses on white,
  // what was put aside on ink; the bars compare income and expenses.
  const vs = (cur?: number, old?: number) => {
    const c = cur === undefined || old === undefined ? null : change(cur, old)
    if (c === null) return null
    return <span className="vs">{c === 0 ? ui.overview.sameAsPrevious(periodWord(before)) : ui.overview.vsPrevious(changeText(c), periodWord(before))}</span>
  }
  return (
    <div className="month" aria-label={periodLabel(period)}>
      <div className="mtile lav">
        <div className="mtile-hd">
          <span>{ui.overview.income}</span>
          <span className="v num">{formatMaybe(s?.income, { sign: true })}</span>
        </div>
        {vs(s?.income, prev?.income)}
        <SparkBars values={months.map((m) => m.summary.income)} color="var(--violet)" width={84} height={30} />
      </div>
      <div className="mtile">
        <div className="mtile-hd">
          <span>{ui.overview.expensesNet}</span>
          <span className={`v num ${s && s.expenses > 0 ? 'down' : ''}`}>{formatMaybe(s && -s.expenses)}</span>
        </div>
        {vs(s?.expenses, prev?.expenses)}
        <SparkLine values={months.map((m) => m.summary.expenses)} color="var(--red)" width={96} height={30} />
      </div>
      {/* What went to the investment accounts (issue #188): transfers in
          minus out, fees and capital flows, as Resoconti counts it. */}
      <div className="mtile ink aside">
        <div className="mtile-hd">
          <span>{ui.reports.invested}</span>
          <span className={`v num ${s && s.invested < 0 ? 'down' : ''}`}>{formatMaybe(s?.invested)}</span>
        </div>
        {vs(s?.invested, prev?.invested)}
        <SparkBars values={months.map((m) => m.summary.invested)} color="var(--lav)" width={84} height={30} />
      </div>
    </div>
  )
}

/** The period's expenses (issue #128): a ring of the top-level categories
 * with the total in the middle, and a table with each one's amount, share
 * and change from the previous period. */
function ExpensesCard() {
  const { period } = usePeriod()
  const before = previousPeriod(period)
  const report = useCategoryReport(rangeToToday(period, today()))
  const prevReport = useCategoryReport(periodRange(before))
  const categories = useCategories().data ?? []
  const { groups, total, count } = expenseGroups(report.data ?? [], prevReport.data ?? [], categories)
  // Each group's last six months, for its small line (issue #184).
  const six = lastSixMonths(period, today())
  const starts = [0, 1, 2, 3, 4, 5].map((i) => addMonths(six.from, i))
  const trend = useCategoryReport(six, 'month').data ?? []
  const refunded = groups.reduce((s, g) => s + g.refunded, 0)
  const navigate = useNavigate()
  // A category opens Movimenti filtered on it, in this period (issue #130).
  const open = (g: ExpenseGroup) => g.id !== 'others' && navigate(`/movimenti?category=${g.id ?? 'none'}`)
  const color = (g: ExpenseGroup) => (g.category ? categoryColor(g.category, categories) : '#9e9e9e')
  const name = (g: ExpenseGroup) => (g.id === 'others' ? ui.overview.otherCategories : g.category?.name ?? ui.tx.uncategorised)
  return (
    <div className="card expenses">
      <div className="card-hd">
        <h2>{period.kind === 'year' ? ui.overview.expensesOfYear(period.value) : ui.overview.expensesOfMonth(periodWord(period))}</h2>
        <Link to="/resoconti" className="link d-only">{ui.overview.netOfRefundsReports}</Link>
      </div>
      {report.isError ? (
        <LoadError error={report.error} />
      ) : groups.length === 0 ? (
        !report.isLoading && <div className="empty">{ui.overview.nothingYet}</div>
      ) : (
        <div className="exp-body">
          <div className="exp-side">
            <Donut slices={groups.map((g) => ({ key: g.id ?? 'none', value: g.value, color: color(g) }))}>
              <small>{ui.overview.totalExpenses}</small>
              <b className="big num">{formatCents(total, { currency: true })}</b>
              <small>{ui.overview.categoriesCount(count)}</small>
            </Donut>
            <div className="exp-sum">
              <div>{ui.overview.spent}<b className="num">{formatCents(total + refunded)}</b></div>
              <div>{ui.overview.refundedTotal}<b className={`num ${refunded > 0 ? 'up' : ''}`}>{formatCents(refunded, { sign: refunded > 0 })}</b></div>
              <div className="net">{ui.overview.net}<b className="num">{formatCents(total)}</b></div>
            </div>
          </div>
          <table className="exp-table">
            <thead>
              <tr>
                <th>{ui.overview.colCategory}</th>
                <th>{ui.overview.colAmount}</th>
                <th className="d-only">{ui.overview.col6Months}</th>
                <th className="d-only">{ui.overview.colShare}</th>
                <th className="d-only" aria-hidden />
                <th>{ui.overview.colVs(periodWord(before))}</th>
              </tr>
            </thead>
            <tbody>
              {groups.map((g) => (
                <tr key={g.id ?? 'none'} className={g.id === 'others' ? '' : 'go'} onClick={() => open(g)}>
                  <td>
                    <span className="cell">
                      {g.category ? <Tinted color={color(g)} icon={g.category.icon} /> : <span className="ic dot-ic" style={{ '--c': '#9e9e9e' } as CSSProperties}><i /></span>}
                      {g.id === 'others' ? <span>{name(g)}</span> : <Link to={`/movimenti?category=${g.id ?? 'none'}`} onClick={(e) => e.stopPropagation()}>{name(g)}</Link>}
                    </span>
                  </td>
                  <td className="num" title={g.refunded > 0 ? ui.overview.spentRefunded(formatCents(g.value + g.refunded), formatCents(g.refunded)) : undefined}>
                    {g.refunded > 0 && (
                      <span className="refund d-only" aria-label={ui.overview.refunded(formatCents(g.refunded))}>
                        <Undo2 aria-hidden />
                        {formatCents(g.refunded)}
                      </span>
                    )}
                    {formatCents(g.value)}
                  </td>
                  <td className="d-only exp-trend">
                    <SparkLine values={monthlySpent(trend, g.members, starts)} color={color(g)} width={84} height={22} area={false} />
                  </td>
                  <td className="num muted d-only">{g.share.toLocaleString(ui.format.locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })}%</td>
                  <td className="d-only">
                    <span className="share-bar">
                      <i style={{ width: `${g.share}%`, background: color(g) }} />
                    </span>
                  </td>
                  <td>
                    <span className={`delta num ${g.change === null || g.change === 0 ? '' : g.change < 0 ? 'up' : 'down'}`}>
                      {g.change === null ? ui.overview.newThisPeriod : changeText(g.change)}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function RecurringCard() {
  // A due date opens its series' edit panel over the page (issue #130).
  const panel = useCustomPanel()
  const edit = (id: string) => panel.open(<SeriesPanel key={id} id={id} onClose={panel.close} />)
  const seriesQ = useSeries()
  const series = seriesQ.data ?? []
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const rows = series
    .flatMap((s) => [
      ...s.pending.map((o) => ({ s, date: o.date, pending: true })),
      ...(s.next_due ? [{ s, date: s.next_due, pending: !s.auto_post }] : []),
    ])
    .sort((a, b) => (a.date < b.date ? -1 : 1))
    .slice(0, 6)
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{ui.overview.nextRecurring}</h2>
        <Link to="/ricorrenze">{ui.actions.allF}</Link>
      </div>
      {seriesQ.isError ? <LoadError error={seriesQ.error} /> : rows.length === 0 && !seriesQ.isLoading && <div className="empty">{ui.overview.nothingYet}</div>}
      <div className="list">
        {rows.map(({ s, date, pending }) => {
          const cat = categories.find((c) => c.id === s.category_id)
          const acc = accounts.find((a) => a.id === s.account_id)
          const color = s.kind === 'transfer' ? accounts.find((a) => a.id === s.to_account_id)?.color ?? '#64748b' : cat ? categoryColor(cat, categories) : '#64748b'
          return (
            <button type="button" className="row" key={s.id + date} onClick={() => edit(s.id)}>
              {/* The due date as a calendar leaf (issue #184). */}
              <span className="leaf" style={{ '--c': color } as CSSProperties} aria-hidden>
                <span>{ui.dates.monthsShort[Number(date.slice(5, 7)) - 1]}</span>
                <b>{Number(date.slice(8, 10))}</b>
              </span>
              <div className="m">
                <b>{seriesTitle(s, accounts, true)}</b>
                <small>
                  {s.kind === 'transfer' ? ui.overview.transfer : acc?.name}
                </small>
              </div>
              <span className="row-end">
                <span className={`tag ${pending ? 'todo' : ''}`}>{pending ? ui.overview.toConfirm : ui.overview.automatic}</span>
                <Money cents={s.amount} sign={s.amount > 0 && s.kind !== 'transfer'} tone={s.kind === 'transfer' ? 'plain' : 'income'} className="strong" />
              </span>
            </button>
          )
        })}
      </div>
    </div>
  )
}

export function transactionTitle(t: Transaction, accounts: Account[]): string {
  if (t.leg === 'fee') return ui.tx.fee
  if (t.transfer) {
    return `${accountName(accounts, t.transfer.from_account_id)} → ${accountName(accounts, t.transfer.to_account_id)}`
  }
  return movementName(t)
}

/** The rows «Ultimi movimenti» shows. */
const LATEST_ROWS = 6

export function LatestCard() {
  // Late cashbacks show under their expense, not as rows of their own: when
  // the newest movements are mostly those, ask for more until the card has
  // its rows or there is nothing more (issue #204).
  const latest = useTransactions({}, LATEST_ROWS * 3)
  const shown = foldLateCashbacks(latest.data?.pages.flatMap((p) => p.items) ?? [])
  const { hasNextPage, isFetchingNextPage, isFetchNextPageError, fetchNextPage } = latest
  const short = shown.length < LATEST_ROWS && hasNextPage
  // Once per page that arrives: a page can come and go between two renders.
  const pages = latest.data?.pages.length ?? 0
  useEffect(() => {
    if (short && !isFetchingNextPage && !isFetchNextPageError) void fetchNextPage()
  }, [short, pages, isFetchingNextPage, isFetchNextPageError, fetchNextPage])
  const rows = shown.slice(0, LATEST_ROWS)
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const open = useTransactionPanel()
  const now = today()
  return (
    <div className="card">
      <div className="card-hd">
        <h2>{ui.overview.latest}</h2>
        <Link to="/movimenti">{ui.actions.all}</Link>
      </div>
      {latest.isError ? <LoadError error={latest.error} /> : latest.isSuccess && !hasNextPage && rows.length === 0 && <div className="empty">{ui.overview.nothingYet}</div>}
      <div className="list">
        {/* Grouped by day, each with its total (issue #184); a transfer
            moves money between accounts and counts nothing; a split shows
            its parts (issue #216). */}
        {groupDays(rows, false).map((day) => (
          <div className="day" key={day.date}>
            <div className="day-hd">
              <span>{relativeDay(day.date, now)}</span>
              <span className="num">{formatCents(day.total, { sign: day.total > 0 })}</span>
            </div>
        {withFeesUnderTransfers(day.items, false).map(({ t }) => {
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
                <b>
                  {transactionTitle(t, accounts)}
                  {t.draft && <span className="tag draft">{ui.tx.draft}</span>}
                </b>
                <small>
                  {tr ? ui.overview.transfer : cat?.name ?? ui.tx.uncategorised} · {t.account_id ? accountName(accounts, t.account_id) : ui.tx.noAccount}
                </small>
              </div>
              <Money cents={tr ? tr.amount : t.amount} sign={!tr && t.amount > 0} tone={tr ? 'plain' : 'income'} className="strong" />
            </button>
          )
        })}
          </div>
        ))}
      </div>
    </div>
  )
}

export function OverviewPage() {
  const { period, setPeriod } = usePeriod()
  const open = useTransactionPanel()
  return (
    <Page
      title={ui.nav.overview}
      phone={{ period: <PeriodBar value={period} onChange={setPeriod} /> }}
      actions={
        <>
          <SearchBox />
          <PeriodPicker value={period} onChange={setPeriod} />
          <button type="button" className="btn dark new-tx" onClick={() => open(null)}>
            <Plus />
            {ui.actions.newTransaction}
          </button>
        </>
      }
    >
      <OverviewYearStory />
      <div className="ov-top">
        <NetWorthCard />
        <MonthCard />
      </div>
      <OverviewOwedCard />
      <OverviewBudgetsCard month={period.kind === 'month' ? period.value : today().slice(0, 7)} />
      <ExpensesCard />
      <div className="ov-bottom">
        <RecurringCard />
        <LatestCard />
      </div>
    </Page>
  )
}
