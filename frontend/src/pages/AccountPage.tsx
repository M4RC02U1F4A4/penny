import { useMemo, useState, type CSSProperties } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { Archive, ArrowLeftRight, ArrowRight, ArchiveRestore, ChevronDown, CircleAlert, Clock, ListChecks, Pencil, Plus, Receipt, Scale, Trash2 } from 'lucide-react'
import { del } from '../api/client'
import { useAccounts, useAllTransactions, useCapitalFlows, useCategories, useInvestments, useNetWorth, useSeries, useTransactions, useValuations, useWrite, writes } from '../api/queries'
import type { Account, Category, Transaction } from '../api/types'
import { CategoryPill, Tinted, categoryColor } from '../components/CategoryPill'
import { useConfirm } from '../components/Confirm'
import { Icon } from '../components/Icon'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { LineChart } from '../components/charts/LineChart'
import { ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { movementName } from '../lib/movements'
import { addDays, formatDayHeading, formatDayMonth, formatDayMonthLong, formatLong, inText, today } from '../lib/dates'
import { groupDays, withFeesUnderTransfers, type ListRow } from '../lib/days'
import { formatCents, formatMaybe } from '../lib/money'
import { AccountDialog } from './AccountPanel'
import { SpotCheck } from './SpotCheck'
import { ValuationDialog } from './ValuationDialog'
import { Page, useTransactionPanel } from './panels'
import { ChartRangePicker, axisLabels, chartChange, chartWindow, useChartRange } from '../components/ChartRange'
import '../styles/account.css'
import { PotsCard } from './goals/Goals'

/** A movement of the account as one line. A transfer's fee paid by this
 * account is a line of its own, nested under the transfer when both are
 * here (issue #16, withFeesUnderTransfers); a split's parts are lines of
 * their own (issue #216). */
type Line = ListRow


function LineRow({ line, account, accounts, categories, invest, onOpen }: {
  line: Line
  account: Account
  accounts: Account[]
  categories: Category[]
  invest: boolean
  onOpen: () => void
}) {
  const { t, nested } = line
  const amount = t.amount
  const tr = t.transfer
  const year = Number(today().slice(0, 4))
  if (t.leg === 'fee') {
    const cat = categories.find((c) => c.id === t.category_id)
    const of = nested || !tr ? ui.tx.feeOfAbove : ui.tx.feeOf(accountName(accounts, tr.from_account_id), accountName(accounts, tr.to_account_id))
    return (
      <button type="button" className={`tx acc-tx fee ${nested ? 'nested' : ''}`} onClick={onOpen}>
        {cat ? (
          <Tinted color={categoryColor(cat, categories)} icon={cat.icon} />
        ) : (
          <span className="ic" style={{ '--c': '#94a3b8' } as CSSProperties}>
            <Receipt />
          </span>
        )}
        <span className="tx-main">
          <b>
            <span className="tx-title">{ui.tx.fee}</span>
          </b>
          <small>{invest ? [formatDayMonth(t.date, year), cat?.name ?? ui.tx.uncategorised].join(' · ') : of}</small>
        </span>
        {!invest && (
          <span className="tx-cat">{cat ? <CategoryPill category={cat} all={categories} /> : <span className="pill plain">{ui.tx.uncategorised}</span>}</span>
        )}
        <span className="tx-amt strong">
          <Money cents={amount} tone="income" />
        </span>
      </button>
    )
  }
  if (tr) {
    const other = accounts.find((a) => a.id === (tr.from_account_id === account.id ? tr.to_account_id : tr.from_account_id))
    const into = tr.to_account_id === account.id
    const parts = [invest ? formatDayMonth(t.date, year) : null, invest ? (into ? ui.accountPage.deposit : ui.accountPage.withdrawal) : ui.tx.transfer]
    return (
      <button type="button" className="tx acc-tx" onClick={onOpen}>
        <span className="ic" style={{ '--c': other?.color ?? '#d97706' } as CSSProperties}>
          <ArrowLeftRight />
        </span>
        <span className="tx-main">
          <b>
            <span className="tx-transfer">
              <span>{accountName(accounts, tr.from_account_id)}</span>
              <ArrowRight />
              <span>{accountName(accounts, tr.to_account_id)}</span>
            </span>
          </b>
          <small>
            {parts.filter(Boolean).join(' · ')}
          </small>
        </span>
        {!invest && (
          <span className="tx-cat">
            <span className="pill plain">{ui.tx.transfer}</span>
          </span>
        )}
        <span className="tx-amt strong">
          <Money cents={amount} sign={amount > 0} tone={invest ? 'plain' : 'income'} />
        </span>
      </button>
    )
  }
  const cat = categories.find((c) => c.id === t.category_id)
  const title = movementName(t)
  // A cashback (issue #110): under its expense when that is here too.
  const sub = t.cashback_of
    ? [invest ? formatDayMonth(t.date, year) : null, nested ? ui.tx.cashbackOfAbove : ui.tx.cashbackOfExpense].filter(Boolean).join(' · ')
    : invest
    ? [
        formatDayMonth(t.date, year),
        t.capital_flow
          ? amount > 0
            ? ui.accountPage.capitalIn
            : ui.accountPage.capitalOut
          : amount > 0
            ? ui.accountPage.insideIn
            : ui.accountPage.insideOut,
      ].join(' · ')
    : t.merchant_name
      ? t.description || t.note
      : t.note
  return (
    <button type="button" className={`tx acc-tx ${t.cashback_of && nested ? 'fee nested' : ''} ${t.draft ? 'is-draft' : ''}`} onClick={onOpen}>
      {cat ? (
        <Tinted color={categoryColor(cat, categories)} icon={cat.icon} />
      ) : (
        <span className="ic" style={{ '--c': '#94a3b8' } as CSSProperties}>
          {invest ? <Receipt /> : <CircleAlert />}
        </span>
      )}
      <span className="tx-main">
        <b>
          <span className="tx-title">{title}</span>
          {t.capital_flow && <span className="tag capital">{t.amount < 0 ? ui.tx.capitalOut : ui.tx.capitalIn}</span>}
          {t.draft ? <span className="tag draft">{ui.tx.draft}</span> : t.needs_review && <span className="tag review">{ui.tx.toReview}</span>}
        </b>
        {sub && <small>{sub}</small>}
      </span>
      {!invest && <span className="tx-cat">{cat ? <CategoryPill category={cat} all={categories} /> : <span className="pill plain">{ui.tx.pickCategory}</span>}</span>}
      <span className="tx-amt strong">
        <Money cents={amount} sign={amount > 0} tone="income" />
      </span>
    </button>
  )
}

function Valuations({ account }: { account: Account }) {
  const vals = (useValuations(account.id).data ?? []).slice(0, 6)
  const oldest = vals[vals.length - 1]?.date
  // Money paid in or taken out between two valuations: transfer legs and
  // capital flows; the account's other movements are part of the gain.
  const flows = useCapitalFlows(account.id, oldest, undefined, !!oldest)
  const remove = useWrite((id: string) => del(`/valuations/${id}`))
  const ask = useConfirm()
  return (
    <div className="card acc-card">
      <div className="card-hd pad">
        <h2>{ui.accountPage.valuations}</h2>
        <span className="link">{ui.accountPage.valuationsHint}</span>
      </div>
      <div className="val-list">
        {vals.map((v, i) => {
          const prev = vals[i + 1]
          const between = prev && flows ? flows.filter((f) => f.date > prev.date && f.date <= v.date).reduce((s, f) => s + f.amount, 0) : 0
          const diff = prev && flows ? v.value - prev.value - between : null
          return (
            <div className="val-row" key={v.id}>
              <span className="val-date">
                {formatLong(v.date)}
                {i === 0 && <small>{ui.accountPage.last}</small>}
              </span>
              <span className="num strong">{formatCents(v.value)}</span>
              <span className={`num ${diff === null ? '' : diff >= 0 ? 'up' : 'down'}`}>{diff === null ? '' : formatCents(diff, { sign: true })}</span>
              <button type="button" className="icon-btn" aria-label={ui.actions.delete} onClick={async () =>
                  (await ask({ title: ui.confirm.valuation(formatLong(v.date)), body: ui.confirm.valuationBody })) && remove.mutate(v.id)
                }>
                <Trash2 />
              </button>
            </div>
          )
        })}
      </div>
      <p className="footnote pad">{ui.accountPage.valuationsNote}</p>
    </div>
  )
}

/** The movements of an investment dated after today (issue #270): one line
 * with how many, their sum and the last day, that opens on the list. */
function ToCome({ account, accounts, categories, now, onOpen }: {
  account: Account
  accounts: Account[]
  categories: Category[]
  now: string
  onOpen: (t: Transaction) => void
}) {
  const [open, setOpen] = useState(false)
  const items = useAllTransactions({ account: account.id, from: addDays(now, 1) }, true)
  if (!items?.length) return null
  const lines = withFeesUnderTransfers(items, false)
  const last = items[0]!.date
  const by = formatDayMonth(last, Number(now.slice(0, 4)))
  return (
    <>
      <button type="button" className="to-come" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Clock />
        <span>
          <b>{ui.accountPage.toCome(lines.filter((l) => !l.nested).length)}</b> · <Money cents={items.reduce((n, t) => n + (t.draft ? 0 : t.amount), 0)} sign tone="income" />{' '}
          {items[items.length - 1]!.date === last ? ui.accountPage.toComeOn(by) : ui.accountPage.toComeBy(by)}
        </span>
        <ChevronDown />
      </button>
      {open && (
        <div className="to-come-list">
          {lines.map((l) => (
            <LineRow key={l.t.id} line={l} account={account} accounts={accounts} categories={categories} invest onOpen={() => onOpen(l.t)} />
          ))}
        </div>
      )}
    </>
  )
}

export function AccountPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const accountsQ = useAccounts(true)
  const accounts = accountsQ.data
  const account = accounts?.find((a) => a.id === id)
  const categories = useCategories().data ?? []
  const series = useSeries().data ?? []
  const now = today()
  const [range, setRange] = useChartRange(now)
  const win = chartWindow(range, now, account?.opening_date)
  const points = useNetWorth({ from: win.from, to: win.to }, id).data ?? []
  // The headline and its change follow the chart's period (issue #108).
  const change = chartChange(range, now, account?.opening_date)
  const base = change.base ?? change.at
  const before = useNetWorth({ from: base, to: base }, id, change.base !== null).data?.[0]?.value
  const atEnd = useNetWorth({ from: change.at, to: change.at }, id, change.past).data?.[0]?.value
  // An investment lists what happened up to today: what is still to come,
  // mostly late cashbacks, is in its own line (issue #270).
  const query = useTransactions({ account: id, to: account?.kind === 'investment' ? now : undefined }, 100, !!account)
  const items = useMemo(() => query.data?.pages.flatMap((p) => p.items) ?? [], [query.data])
  const count = query.data?.pages[0]?.totals.count
  const returns = useInvestments().data?.items.find((r) => r.account_id === id)
  const [dialog, setDialog] = useState<'edit' | 'value' | null>(null)
  // "Spunta i movimenti" (issue #157): the list becomes a check, until Fine.
  const [checking, setChecking] = useState(false)
  const openTx = useTransactionPanel()
  const update = useWrite(writes.updateAccount)
  const ask = useConfirm()
  // Archiving asks first (issue #182); restoring does not.
  const toggleArchive = async (a: Account) => {
    if (!a.archived && !(await ask({ title: ui.confirm.archiveAccount(a.name), body: ui.confirm.archiveAccountBody, action: ui.accountPage.archive, icon: 'archive' }))) return
    update.mutate({ id: a.id, archived: !a.archived })
  }

  if (accountsQ.isError)
    return (
      <Page title={ui.nav.accounts} phone={{ back: '/' }}>
        <LoadError error={accountsQ.error} className="card" />
      </Page>
    )
  if (!accounts) return null
  if (!account) return <Page title={ui.nav.accounts} phone={{ back: '/' }}><div className="card empty">{ui.errors.not_found}</div></Page>

  const invest = account.kind === 'investment'
  const lines = withFeesUnderTransfers(items, false)
  // One account's list: its transfers move its money.
  const days = groupDays(items, true).map((d) => ({ ...d, lines: withFeesUnderTransfers(d.items, false) }))
  const seriesCount = series.filter((s) => [s.account_id, s.to_account_id].includes(account.id)).length
  const value = change.past ? atEnd : account.balance
  const delta = change.base === null || before === undefined || value === undefined ? null : value - before
  const open = (t: Transaction) => openTx(t)

  return (
    <Page
      title={
        <span className="acc-title">
          <span className="ic sq big-ic" style={{ '--c': account.color } as CSSProperties}>
            <Icon name={account.icon} />
          </span>
          <span className="acc-title-t">
            {account.name}
            <small>
              {ui.account.kinds[account.kind]} · {inText(ui.account.subtypes[account.subtype] ?? '')}
              {account.archived && ` · ${ui.accountPage.archived}`}
            </small>
          </span>
        </span>
      }
      phone={{
        title: account.name,
        back: '/',
        subtitle: `${ui.account.kinds[account.kind]} · ${inText(ui.account.subtypes[account.subtype] ?? '')}${account.archived ? ` · ${ui.accountPage.archived}` : ''}`,
        more: [
          ...(invest ? [] : [{ label: ui.accountPage.check, onClick: () => setChecking(!checking) }]),
          { label: ui.accountPage.edit, onClick: () => setDialog('edit') },
          { label: account.archived ? ui.accountPage.unarchive : ui.accountPage.archive, onClick: () => void toggleArchive(account) },
        ],
        primary: invest
          ? { label: ui.investments.updateValue, onClick: () => setDialog('value') }
          : { label: ui.actions.newTransaction, onClick: () => openTx(null, { kind: 'expense', account: account.id }) },
      }}
      actions={
        <>
          <button type="button" className="btn" onClick={() => setDialog('edit')}>
            <Pencil />
            {ui.accountPage.edit}
          </button>
          {!invest && (
            <button type="button" className="btn" aria-pressed={checking} onClick={() => setChecking(!checking)}>
              <ListChecks />
              {ui.accountPage.check}
            </button>
          )}
          <button type="button" className="btn" onClick={() => void toggleArchive(account)}>
            {account.archived ? <ArchiveRestore /> : <Archive />}
            {account.archived ? ui.accountPage.unarchive : ui.accountPage.archive}
          </button>
          {invest ? (
            <button type="button" className="btn dark" onClick={() => setDialog('value')}>
              <Scale />
              {ui.investments.updateValue}
            </button>
          ) : (
            <button type="button" className="btn dark new-tx" onClick={() => openTx(null, { kind: 'expense', account: account.id })}>
              <Plus />
              {ui.actions.newTransaction}
            </button>
          )}
        </>
      }
    >
      {dialog === 'edit' && <AccountDialog account={account} onClose={() => setDialog(null)} onDeleted={() => navigate('/')} />}
      {dialog === 'value' && <ValuationDialog account={account} onClose={() => setDialog(null)} />}
      <div className="ov-top">
        <div className={`card nw hero ${invest ? 'invest' : 'cash'}`}>
          <div className="nw-hd">
            <div>
              <div className="lbl">
                {change.past
                  ? (invest ? ui.accountPage.valueAt : ui.accountPage.balanceAt)(formatLong(change.at))
                  : invest
                    ? ui.accountPage.valueToday
                    : ui.accountPage.balanceToday}
              </div>
              <div className={`big num ${(value ?? 0) < 0 ? 'down' : ''}`}>{formatMaybe(value, { currency: true })}</div>
              <div className="nw-delta">
                {invest && !change.past ? (
                  <span className="muted">
                    {account.last_valuation_date
                      ? `${ui.accountPage.valuationOf(formatDayMonthLong(account.last_valuation_date))} · ${
                          items.some((t) => t.date > account.last_valuation_date!) ? ui.accountPage.movesAfter : ui.accountPage.noMovesAfter
                        }`
                      : ui.investments.noValuation}
                  </span>
                ) : (
                  delta !== null && (
                    <>
                      <span className={`nw-tag num ${delta < 0 ? 'neg' : ''}`}>{formatCents(delta, { sign: true, currency: true })}</span>
                      <span className="lbl">{change.label}</span>
                    </>
                  )
                )}
              </div>
            </div>
            <div className="acc-chart-tools">
              {invest && (
                <span className="legend">
                  <i /> {ui.accountPage.valuationLegend}
                </span>
              )}
              <ChartRangePicker value={range} onChange={setRange} now={now} first={account.opening_date} />
            </div>
          </div>
          <LineChart points={points} labels={axisLabels(win.from, win.axisTo)} axis={{ from: win.from, to: win.axisTo }} height={120} color="#ffffff" areaColor="var(--lav)"
            fill={!invest} marks={invest ? (account.last_valuation_date ? [account.last_valuation_date] : []) : undefined} />
        </div>
        <div className="card acc-details">
          <h2>{ui.accountPage.details}</h2>
          <dl>
            <dt>{ui.accountPage.openedOn}</dt>
            <dd>{formatLong(account.opening_date)}</dd>
            <dt>{ui.accountPage.openingBalance}</dt>
            <dd className="num">{formatCents(account.opening_balance, { currency: true })}</dd>
            {invest ? (
              <>
                <dt>{ui.accountPage.paidIn}</dt>
                <dd className="num">{formatMaybe(returns?.total.net_paid_in, { currency: true })}</dd>
                {(returns?.total.cashback ?? 0) > 0 && (
                  <>
                    <dt className="sub">{ui.accountPage.ofWhichCashback}</dt>
                    <dd className="num sub">{formatCents(returns!.total.cashback, { currency: true })}</dd>
                  </>
                )}
                <dt>{ui.accountPage.gain}</dt>
                <dd className={`num ${(returns?.total.gain ?? 0) >= 0 ? 'up' : 'down'}`}>{formatMaybe(returns?.total.gain, { sign: true, currency: true })}</dd>
              </>
            ) : (
              <>
                <dt>{ui.accountPage.movements}</dt>
                <dd className="num">{count ?? '—'}</dd>
                <dt>{ui.accountPage.series}</dt>
                <dd className="num">{seriesCount}</dd>
              </>
            )}
          </dl>
          {invest ? (
            <Link className="link-blue" to="/investimenti">
              {ui.accountPage.returnsLink}
            </Link>
          ) : (
            <p className="faint small">{ui.accountPage.cashNote}</p>
          )}
        </div>
      </div>
      {invest ? (
        <div className="acc-grid">
          <Valuations account={account} />
          <div className="card acc-card">
            <div className="card-hd pad">
              <h2>{ui.accountPage.list}</h2>
              <span className="link">{ui.accountPage.investList}</span>
            </div>
            <ToCome key={account.id} account={account} accounts={accounts} categories={categories} now={now} onOpen={open} />
            {lines.slice(0, 8).map((l) => (
              <LineRow key={l.t.id} line={l} account={account} accounts={accounts} categories={categories} invest onOpen={() => open(l.t)} />
            ))}
            {query.isError ? <LoadError error={query.error} /> : lines.length === 0 && !query.isLoading && <div className="empty">{ui.overview.nothingYet}</div>}
          </div>
        </div>
      ) : checking ? (
        <SpotCheck account={account} accounts={accounts} categories={categories} onDone={() => setChecking(false)} />
      ) : (
        <>
          <PotsCard account={account} />
          <div className="card tx-list">
            <div className="card-hd pad">
              <h2>{ui.accountPage.list}</h2>
              <Link to={`/movimenti?account=${account.id}`} className="link">
                {ui.accountPage.openFiltered}
              </Link>
            </div>
            {query.isError ? <LoadError error={query.error} /> : days.length === 0 && !query.isLoading && <div className="empty">{ui.overview.nothingYet}</div>}
            {days.map((d) => (
              <section key={d.date} className="tx-day">
                <header>
                  <span>{formatDayHeading(d.date, Number(now.slice(0, 4)))}</span>
                  <span className={`num ${d.total > 0 ? 'up' : d.total < 0 ? 'down' : ''}`}>{formatCents(d.total, { sign: d.total > 0 })}</span>
                </header>
                {d.lines.map((l) => (
                  <LineRow key={l.t.id} line={l} account={account} accounts={accounts} categories={categories} invest={false} onOpen={() => open(l.t)} />
                ))}
              </section>
            ))}
            {query.hasNextPage && (
              <button type="button" className="btn ghost more" onClick={() => query.fetchNextPage()}>
                {ui.actions.loadMore}
              </button>
            )}
          </div>
        </>
      )}
    </Page>
  )
}
