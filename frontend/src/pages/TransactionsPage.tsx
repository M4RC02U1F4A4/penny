import { useMemo, useState, type CSSProperties, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { ArrowLeftRight, ArrowRight, ChevronDown, CircleAlert, Divide, ListChecks, Plus, Receipt, X } from 'lucide-react'
import { useAccounts, useCategories, useEvents, useMerchants, useTransactions, useWrite, writes, type TransactionFilter } from '../api/queries'
import type { Account, BudgetEvent, Category, Transaction } from '../api/types'
import { CategoryPill, Tinted, categoryColor } from '../components/CategoryPill'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { PeriodBar, PeriodPicker, periodRange, usePeriod } from '../components/period'
import { SearchBox } from '../components/Shell'
import { ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { formatDayHeading, formatDayMonth, today } from '../lib/dates'
import { formatCents } from '../lib/money'
import { useDebounced } from '../lib/useDebounced'
import { usePopover } from '../lib/usePopover'
import { Page, useOpenTransactionId, useTransactionPanel } from './panels'
import { percentText } from './TransactionPanel'
import { AnalysisView } from './movements/AnalysisView'
import { CompareView } from './movements/CompareView'
import '../styles/transactions.css'

/** The account of a row, after a dot of its colour (D3, issue #171). */
function AccCell({ accounts, id, children }: { accounts: Account[]; id: string | null | undefined; children: ReactNode }) {
  const a = id ? accounts.find((x) => x.id === id) : undefined
  return (
    <span className="tx-acc muted">
      {a && <i className="acc-dot" style={{ background: a.color }} />}
      {children}
    </span>
  )
}

function Chip({ label, value, onChange, options }: { label: string; value: string; onChange: (v: string) => void; options: [string, string][] }) {
  return (
    <label className="chip">
      <span className="muted">{label}:</span>
      <select value={value} onChange={(e) => onChange(e.target.value)} aria-label={label}>
        {options.map(([v, l]) => (
          <option key={v} value={v}>
            {l}
          </option>
        ))}
      </select>
    </label>
  )
}


/** A row of a transaction list: a fee leg comes right after its transfer's
 * row, and a cashback right after its expense (issue #110), nested under
 * it, when that row is in the same list. */
export interface ListRow {
  t: Transaction
  nested: boolean
  /** The row that stands for a whole split (issue #140), its parts nested
   * under it. */
  splitHead?: boolean
  /** On a split's head, the parts in the list and their sum: a filter can
   * leave some out (issue #147). */
  shown?: { count: number; amount: number }
}

export function withFeesUnderTransfers(items: Transaction[]): ListRow[] {
  const fees = items.filter((t) => t.leg === 'fee' && items.some((o) => o.transfer_id === t.transfer_id && o.leg !== 'fee'))
  const cashbacks = items.filter((t) => t.cashback_of && items.some((o) => o.id === t.cashback_of))
  const out: ListRow[] = []
  const headed = new Set<string>()
  for (const t of items) {
    if (fees.includes(t) || cashbacks.includes(t)) continue
    if (t.split_id) {
      if (headed.has(t.split_id)) continue
      headed.add(t.split_id)
      // The parts in the order they were entered, not newest first.
      const order = t.split?.part_ids ?? []
      const parts = items.filter((p) => p.split_id === t.split_id)
      out.push({ t, nested: false, splitHead: true, shown: { count: parts.length, amount: parts.reduce((n, p) => n + p.amount, 0) } })
      parts.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id))
      for (const p of parts) out.push({ t: p, nested: true })
      continue
    }
    out.push({ t, nested: false })
    for (const c of cashbacks) if (c.cashback_of === t.id) out.push({ t: c, nested: true })
    const next = items[items.indexOf(t) + 1]
    const lastOfTransfer = t.transfer_id && t.leg !== 'fee' && !(next && next.transfer_id === t.transfer_id && next.leg !== 'fee')
    if (lastOfTransfer) for (const f of fees) if (f.transfer_id === t.transfer_id) out.push({ t: f, nested: true })
  }
  return out
}

/** The fee of a transfer as a row of its own: its category, the account
 * that paid it, and the money out. Clicking it opens the transfer. */
function FeeRow({ t, accounts, categories, selected, onOpen, nested }: {
  t: Transaction
  accounts: Account[]
  categories: Category[]
  selected: boolean
  onOpen: () => void
  nested: boolean
}) {
  const cat = categories.find((c) => c.id === t.category_id)
  const tr = t.transfer
  const where = accountName(accounts, t.account_id)
  const of = nested || !tr ? ui.tx.feeOfAbove : ui.tx.feeOf(accountName(accounts, tr.from_account_id), accountName(accounts, tr.to_account_id))
  return (
    <button type="button" className={`tx fee ${nested ? 'nested' : ''} ${selected ? 'selected' : ''}`} onClick={onOpen} aria-current={selected}>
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
        <small className="d-only">{of}</small>
        <small className="m-only">{[cat?.name ?? ui.tx.uncategorised, where].join(' · ')}</small>
      </span>
      <span className="tx-cat">{cat ? <CategoryPill category={cat} all={categories} /> : <span className="pill plain">{ui.tx.uncategorised}</span>}</span>
      <AccCell accounts={accounts} id={t.account_id}>{where}</AccCell>
      <span className="tx-amt strong">
        <Money cents={t.amount} tone="income" />
      </span>
    </button>
  )
}

/** A split payment (issue #140): one row for the whole payment, with its
 * parts nested under it; either opens the split. */
function SplitRow({ t, accounts, categories, selected, onOpen, part, shown }: {
  t: Transaction
  accounts: Account[]
  categories: Category[]
  selected: boolean
  onOpen: () => void
  part: boolean
  shown?: ListRow['shown']
}) {
  const cat = categories.find((c) => c.id === t.category_id)
  const sp = t.split
  if (part) {
    return (
      <button type="button" className={`tx part nested ${selected ? 'selected' : ''}`} onClick={onOpen} aria-current={selected}>
        {cat ? <Tinted color={categoryColor(cat, categories)} icon={cat.icon} /> : <span className="ic" style={{ '--c': '#94a3b8' } as CSSProperties}><CircleAlert /></span>}
        <span className="tx-main">
          <b><span className="tx-title">{cat?.name ?? ui.tx.uncategorised}</span></b>
          <small className="m-only">{ui.tx.splitPart}</small>
        </span>
        <span className="tx-cat">{cat ? <CategoryPill category={cat} all={categories} /> : <span className="pill plain">{ui.tx.uncategorised}</span>}</span>
        <span className="tx-acc muted" />
        <span className="tx-amt"><Money cents={t.amount} tone="income" /></span>
      </button>
    )
  }
  const n = sp?.parts.length ?? 0
  return (
    <button type="button" className={`tx ${selected ? 'selected' : ''}`} onClick={onOpen} aria-current={selected}>
      <span className="ic" style={{ '--c': '#64748b' } as CSSProperties}><Divide /></span>
      <span className="tx-main">
        <b><span className="tx-title">{sp?.merchant_name || sp?.description || ui.tx.split}</span></b>
        <small>{ui.tx.splitInto(n)}</small>
      </span>
      <span className="tx-cat"><span className="pill plain">{ui.tx.splitCategories(new Set(sp?.parts.map((p) => p.category_id)).size)}</span></span>
      <AccCell accounts={accounts} id={t.account_id}>{accountName(accounts, t.account_id)}</AccCell>
      <span className="tx-amt strong">
        {sp && shown && shown.count < n ? (
          <>
            <Money cents={shown.amount} tone="income" />
            <small className="tx-amt-of">{ui.tx.splitOf(formatCents(Math.abs(sp.amount)))}</small>
          </>
        ) : (
          <Money cents={sp?.amount ?? t.amount} tone="income" />
        )}
      </span>
    </button>
  )
}

/** The cashback of an expense as a row of its own: on the account it goes
 * to, as income or capital paid in. Clicking it opens the expense. */
function CashbackRow({ t, of, accounts, categories, selected, onOpen, nested }: {
  t: Transaction
  of?: Transaction
  accounts: Account[]
  categories: Category[]
  selected: boolean
  onOpen: () => void
  nested: boolean
}) {
  const cat = categories.find((c) => c.id === t.category_id)
  const where = accountName(accounts, t.account_id)
  const share = of?.cashback_bp != null ? ui.tx.cashbackShare(percentText(of.cashback_bp)) : ui.tx.cashbackOfExpense
  return (
    <button type="button" className={`tx fee ${nested ? 'nested' : ''} ${selected ? 'selected' : ''}`} onClick={onOpen} aria-current={selected}>
      {cat ? (
        <Tinted color={categoryColor(cat, categories)} icon={cat.icon} />
      ) : (
        <span className="ic" style={{ '--c': '#10a861' } as CSSProperties}>
          <Receipt />
        </span>
      )}
      <span className="tx-main">
        <b>
          <span className="tx-title">{ui.form.cashback}</span>
          {t.capital_flow && <span className="tag capital">{ui.tx.capitalIn}</span>}
        </b>
        <small className="d-only">{[share, where].join(' · ')}</small>
        <small className="m-only">{[cat?.name ?? ui.form.cashback, where].join(' · ')}</small>
      </span>
      <span className="tx-cat">{cat && <CategoryPill category={cat} all={categories} />}</span>
      <AccCell accounts={accounts} id={t.account_id}>{where}</AccCell>
      <span className="tx-amt strong">
        <Money cents={t.amount} sign tone="income" />
      </span>
    </button>
  )
}

function TxRow({ t, accounts, categories, selected, onOpen, asLeg }: {
  t: Transaction
  accounts: Account[]
  categories: Category[]
  selected: boolean
  onOpen: () => void
  /** The list is of one account: a transfer shows as that account's leg. */
  asLeg: boolean
}) {
  const cat = categories.find((c) => c.id === t.category_id)
  const tr = t.transfer
  let icon, title, subtitle, pill, where, amount
  if (tr) {
    const toAcc = accounts.find((a) => a.id === tr.to_account_id)
    icon = (
      <span className="ic" style={{ '--c': toAcc?.color ?? '#d97706' } as CSSProperties}>
        <ArrowLeftRight />
      </span>
    )
    title = (
      <span className="tx-transfer">
        <span>{accountName(accounts, tr.from_account_id)}</span>
        <ArrowRight />
        <span>{accountName(accounts, tr.to_account_id)}</span>
      </span>
    )
    subtitle = (
      <>
        {ui.tx.transfer}
        {tr.note && ` · ${tr.note}`}
      </>
    )
    pill = <span className="pill plain">{ui.tx.transfer}</span>
    where = asLeg ? accountName(accounts, t.account_id) : ui.tx.twoAccounts
    amount = asLeg ? <Money cents={t.amount} sign={t.amount > 0} tone="income" /> : <Money cents={tr.amount} tone="plain" />
  } else {
    icon = cat ? (
      <Tinted color={categoryColor(cat, categories)} icon={cat.icon} />
    ) : (
      <span className="ic" style={{ '--c': '#94a3b8' } as CSSProperties}>
        <CircleAlert />
      </span>
    )
    title = t.merchant_name || t.description || ui.tx.uncategorised
    subtitle = t.merchant_name ? t.description || t.note : t.note
    pill = cat ? <CategoryPill category={cat} all={categories} /> : <span className="pill plain">{ui.tx.pickCategory}</span>
    where = t.account_id ? accountName(accounts, t.account_id) : ui.tx.noAccount
    amount = <Money cents={t.amount} sign={t.amount > 0} tone="income" />
  }
  return (
    <button type="button" className={`tx ${selected ? 'selected' : ''} ${t.draft ? 'is-draft' : ''}`} onClick={onOpen} aria-current={selected}>
      {icon}
      <span className="tx-main">
        <b>
          <span className="tx-title">{title}</span>
          {t.capital_flow && <span className="tag capital">{t.amount < 0 ? ui.tx.capitalOut : ui.tx.capitalIn}</span>}
          {t.draft ? <span className="tag draft">{ui.tx.draft}</span> : t.needs_review && <span className="tag review">{ui.tx.toReview}</span>}
        </b>
        {subtitle && <small className="d-only">{subtitle}</small>}
        <small className="m-only">{tr ? subtitle : [cat?.name ?? ui.tx.uncategorised, where].join(' · ')}</small>
      </span>
      <span className="tx-cat">{pill}</span>
      <AccCell accounts={accounts} id={tr && !asLeg ? null : t.account_id}>{where}</AccCell>
      <span className="tx-amt strong">{amount}</span>
    </button>
  )
}

/** The movements by day, newest first, each day with the money that left
 * or entered the accounts: a transfer moves money between them (unless the
 * list is one account's), its fee leaves them, a draft moves nothing
 * (issue #166). */
export function groupDays(items: Transaction[], account: string) {
  const out: { date: string; items: Transaction[]; total: number }[] = []
  for (const t of items) {
    let d = out[out.length - 1]
    if (!d || d.date !== t.date) {
      d = { date: t.date, items: [], total: 0 }
      out.push(d)
    }
    d.items.push(t)
    if (!t.draft && (!t.transfer_id || account || t.leg === 'fee')) d.total += t.amount
  }
  return out
}

export function TransactionsPage() {
  const [params, setParams] = useSearchParams()
  const { period, setPeriod } = usePeriod()
  // An account opened from its page (?account=) shows its whole history;
  // one picked with the chip follows the period, and picking drops ?account=.
  const opened = params.get('account') ?? ''
  const [picked, setPicked] = useState('')
  const account = opened || picked
  const setAccount = (v: string) => {
    if (opened) {
      const next = new URLSearchParams(params)
      next.delete('account')
      setParams(next, { replace: true })
    }
    setPicked(v)
  }
  // A category opened from the overview (?category=, issue #130) starts the
  // filter; the chip changes it from there.
  const [category, setCategory] = useState(params.get('category') ?? '')
  const [kind, setKind] = useState('')
  const q = params.get('q') ?? ''
  const review = params.get('review') === '1'
  // Drafts only, or everything (issue #166).
  const [state, setState] = useState('')
  const merchant = params.get('merchant') ?? ''
  const merchantName = useMerchants().data?.find((m) => m.id === merchant)?.name
  // A quarter or custom budget opens its own dates (?from=&to=, issue #142);
  // picking a period drops them.
  const from = params.get('from') ?? ''
  const to = params.get('to') ?? ''
  const ownRange = from && to ? { from, to } : null
  // A merchant or account opened from its page shows its whole history.
  const range = merchant || opened ? {} : (ownRange ?? periodRange(period))
  // The list asks the server once the text has stopped changing.
  const search = useDebounced(q)
  const filter: TransactionFilter = { ...range, account, category, kind, q: search, merchant, needs_review: review || undefined, draft: state === 'draft' || undefined }
  // Lista, Analisi or Confronta (issue #180), in the address so Back
  // returns to it.
  const view = params.get('view') === 'analysis' ? 'analysis' : params.get('view') === 'compare' ? 'compare' : ''
  const query = useTransactions(filter, 50, view === '')
  const analysisRange = ownRange ?? periodRange(period)
  const analysisFilter = { kind: kind === 'income' ? ('income' as const) : ('expenses' as const), account, category, merchant }
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const panelOpen = useTransactionPanel()
  const openId = useOpenTransactionId()
  // Several movements picked to put in an event at once (issue #136).
  const [selecting, setSelecting] = useState(false)
  const [chosen, setChosen] = useState<string[]>([])
  const events = (useEvents().data ?? []).filter((e) => e.state !== 'ended')
  const cashIds = new Set(accounts.filter((a) => a.kind === 'cash').map((a) => a.id))
  const pickable = (t: Transaction) => !t.transfer_id && !t.split_id && !t.cashback_of && !t.fee_cost_account_id && !!t.account_id && cashIds.has(t.account_id)
  const open = (t: Transaction | null) => {
    if (!selecting) return panelOpen(t)
    if (t && pickable(t)) setChosen((p) => (p.includes(t.id) ? p.filter((x) => x !== t.id) : [...p, t.id]))
  }
  const stopSelecting = () => {
    setSelecting(false)
    setChosen([])
  }
  const items = useMemo(() => query.data?.pages.flatMap((p) => p.items) ?? [], [query.data])
  const totals = query.data?.pages[0]?.totals

  const days = useMemo(() => groupDays(items, account), [items, account])

  const now = today()
  /** Sets one parameter of the URL ('' removes it), keeping the others. */
  const setParam = (name: string, v: string, replace = true) => {
    const next = new URLSearchParams(params)
    if (v) next.set(name, v)
    else next.delete(name)
    setParams(next, { replace })
  }
  const setQ = (v: string) => setParam('q', v)
  const dropRange = (replace = true) => {
    const next = new URLSearchParams(params)
    next.delete('from')
    next.delete('to')
    setParams(next, { replace })
  }
  const pickPeriod = (p: Parameters<typeof setPeriod>[0]) => {
    if (ownRange) dropRange()
    setPeriod(p)
  }

  return (
    <Page
      title={ui.nav.transactions}
      bodyClass="tx-body"
      phone={{
        period: <PeriodBar value={period} onChange={pickPeriod} />,
        search: view === '' ? <SearchBox placeholder={ui.actions.searchTransactions} value={q} onChange={setQ} /> : undefined,
      }}
      actions={
        <>
          {view === '' && <SearchBox placeholder={ui.actions.searchTransactions} value={q} onChange={setQ} />}
          <PeriodPicker value={period} onChange={pickPeriod} />
          <button type="button" className="btn dark new-tx" onClick={() => open(null)}>
            <Plus />
            {ui.actions.newTransaction}
          </button>
        </>
      }
    >
      <div className="tx-filters">
        <div className="seg tx-views" role="group">
          {(['', 'analysis', 'compare'] as const).map((v) => (
            <button type="button" key={v} aria-pressed={view === v} onClick={() => setParam('view', v, false)}>
              {ui.analysis.views[v === '' ? 'list' : v]}
            </button>
          ))}
        </div>
        <Chip
          label={ui.tx.account}
          value={account}
          onChange={setAccount}
          options={[['', ui.tx.all], ...accounts.map((a): [string, string] => [a.id, a.name])]}
        />
        <Chip
          label={ui.tx.category}
          value={category}
          onChange={setCategory}
          options={[
            ['', ui.tx.allF],
            ['none', ui.tx.uncategorised],
            ...categories.map((c): [string, string] => [c.id, (c.parent_id ? '· ' : '') + c.name]),
          ]}
        />
        <Chip
          label={ui.tx.kind}
          value={kind}
          onChange={setKind}
          options={[['', ui.tx.all], ['expense', ui.tx.kinds.expense], ['income', ui.tx.kinds.income], ['transfer', ui.tx.kinds.transfer]]}
        />
        {view === '' && <Chip label={ui.tx.state} value={state} onChange={setState} options={[['', ui.tx.all], ['draft', ui.tx.drafts]]} />}
        {ownRange && !merchant && !opened && (
          <button type="button" className="chip" onClick={() => dropRange(false)}>
            <span className="muted">{ui.tx.period}:</span> {formatDayMonth(from, Number(to.slice(0, 4)))} – {formatDayMonth(to)} {to.slice(0, 4)} ✕
          </button>
        )}
        {merchant && (
          <button type="button" className="chip" onClick={() => setParam('merchant', '', false)}>
            <span className="muted">{ui.form.merchant}:</span> {merchantName} ✕
          </button>
        )}
        {review && (
          <button type="button" className="chip" onClick={() => setParam('review', '', false)}>
            <span className="tag review">{ui.tx.toReview}</span> ✕
          </button>
        )}
        {view === '' && events.length > 0 && !selecting && (
          <button type="button" className="chip d-only" onClick={() => setSelecting(true)}>
            <ListChecks /> {ui.events.select}
          </button>
        )}
        {view === '' && totals && (
          <span className="tx-totals muted">
            {ui.tx.count(totals.count)} · <span className="up num">{formatCents(totals.income, { sign: true })}</span> ·{' '}
            <span className={`num ${totals.expenses > 0 ? 'down' : ''}`}>{formatCents(-totals.expenses)}</span>
          </span>
        )}
      </div>
      {view !== '' && kind === 'transfer' && (
        <div className="card">
          <div className="empty">{ui.analysis.transfers}</div>
        </div>
      )}
      {view === 'analysis' && kind !== 'transfer' && <AnalysisView from={analysisRange.from} to={analysisRange.to} filter={analysisFilter} />}
      {view === 'compare' && kind !== 'transfer' && (
        <CompareView from={analysisRange.from} to={analysisRange.to} filter={analysisFilter} period={ownRange ? null : period} />
      )}
      {view === '' && <div className="card tx-list">
        {query.isError ? <LoadError error={query.error} /> : days.length === 0 && !query.isLoading && <div className="empty">{ui.tx.none}</div>}
        {days.map((d) => (
          <section key={d.date} className="tx-day">
            <header>
              <span>{d.date === now ? `${ui.tx.today} · ${formatDayHeading(d.date).toLowerCase()}` : formatDayHeading(d.date)}</span>
              <span className={`num ${d.total > 0 ? 'up' : d.total < 0 ? 'down' : ''}`}>{d.total !== 0 ? formatCents(d.total, { sign: d.total > 0 }) : ''}</span>
            </header>
            {withFeesUnderTransfers(d.items).map(({ t, nested, splitHead, shown }) =>
              t.split_id ? (
                <SplitRow
                  key={(splitHead ? 'head-' : '') + t.id}
                  t={t}
                  accounts={accounts}
                  categories={categories}
                  selected={!selecting && openId === t.split_id}
                  onOpen={() => open(t)}
                  part={nested}
                  shown={shown}
                />
              ) : t.cashback_of ? (
                <CashbackRow
                  key={t.id}
                  t={t}
                  of={d.items.find((o) => o.id === t.cashback_of)}
                  accounts={accounts}
                  categories={categories}
                  selected={openId === t.cashback_of}
                  onOpen={() => open(t)}
                  nested={nested}
                />
              ) : t.leg === 'fee' ? (
                <FeeRow
                  key={t.id}
                  t={t}
                  accounts={accounts}
                  categories={categories}
                  selected={openId === t.transfer_id}
                  onOpen={() => open(t)}
                  nested={nested}
                />
              ) : (
                <TxRow
                  key={t.id}
                  t={t}
                  accounts={accounts}
                  categories={categories}
                  selected={selecting ? chosen.includes(t.id) : openId === (t.transfer_id ?? t.id)}
                  onOpen={() => open(t)}
                  asLeg={!!account}
                />
              ),
            )}
          </section>
        ))}
        {query.hasNextPage && (
          <button type="button" className="btn ghost more" onClick={() => query.fetchNextPage()} disabled={query.isFetchingNextPage}>
            {ui.actions.loadMore}
          </button>
        )}
      </div>}
      {selecting && <SelectionBar picked={chosen} events={events} onDone={stopSelecting} />}
    </Page>
  )
}

/** The bar of a selection in Movimenti (frame 38): how many are picked,
 * and the event to put them in. */
function SelectionBar({ picked, events, onDone }: { picked: string[]; events: BudgetEvent[]; onDone: () => void }) {
  const { open, setOpen, ref } = usePopover()
  const add = useWrite((id: string) => writes.addToEvent({ id, ids: picked }))
  return (
    <div className="sel-bar" ref={ref}>
      <span>{ui.events.selected(picked.length)}</span>
      <button type="button" className="btn" disabled={picked.length === 0 || add.isPending} aria-expanded={open} onClick={() => setOpen(!open)}>
        {ui.events.addTo}
        <ChevronDown />
      </button>
      <button type="button" className="icon-btn" aria-label={ui.events.cancelSelect} onClick={onDone}>
        <X />
      </button>
      {open && (
        <div className="sel-menu" role="menu">
          {events.map((e) => (
            <button type="button" role="menuitem" key={e.id} onClick={() => add.mutate(e.id, { onSuccess: onDone })}>
              <Tinted color={e.color} icon={e.icon} square />
              {e.name}
              <small className="muted">{ui.events.state[e.state]}</small>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
