import { Fragment, useMemo, useState, type CSSProperties, type ReactNode } from 'react'
import { useSearchParams } from 'react-router'
import { ArrowLeftRight, ArrowRight, ChevronDown, CircleAlert, Divide, ListChecks, Plus, Receipt, X } from 'lucide-react'
import { useAccounts, useCategories, useEvents, useMerchants, useTransactions, useWrite, writes, type TransactionFilter } from '../api/queries'
import type { Account, BudgetEvent, Category, Transaction } from '../api/types'
import { CategoryPill, Tinted, categoryColor } from '../components/CategoryPill'
import { FilterMenu, type MenuOption } from '../components/FilterMenu'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { PeriodBar, PeriodPicker, periodRange, usePeriod } from '../components/period'
import { SearchBox } from '../components/Shell'
import { ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { foldLateCashbacks, lateCashback } from '../lib/cashback'
import { formatDayHeading, formatDayMonth, today } from '../lib/dates'
import { formatCents } from '../lib/money'
import { openOwed } from '../lib/owed'
import { useDebounced } from '../lib/useDebounced'
import { usePhone } from '../lib/usePhone'
import { usePopover } from '../lib/usePopover'
import { Page, useOpenTransactionId, useTransactionPanel } from './panels'
import { percentText } from './TransactionPanel'
import { MoreChips, MoreFilters, amountCents, eventOptions, moreCount, noMore, stateOptions, type More } from './movements/MoreFilters'
import { FilterSheet } from './movements/PhoneFilters'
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

/** The category menu: all, uncategorised, then each top category with
 * its subcategories under it (issue #181). */
function categoryOptions(categories: Category[]): MenuOption[] {
  const out: MenuOption[] = [
    { value: '', label: ui.tx.allF, pinned: true },
    { value: 'none', label: ui.tx.uncategorised, pinned: true },
  ]
  for (const top of categories.filter((c) => !c.parent_id)) {
    out.push({ value: top.id, label: top.name, color: categoryColor(top, categories) })
    for (const c of categories.filter((x) => x.parent_id === top.id)) out.push({ value: c.id, label: c.name, parent: top.id })
  }
  return out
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
  // Credited later than its expense (issue #186): say when.
  const later = of && t.date !== of.date ? ui.tx.creditedOn(formatDayMonth(t.date, Number(of.date.slice(0, 4)))) : null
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
        <small className="d-only">{[share, later, where].filter(Boolean).join(' · ')}</small>
        <small className="m-only">{[later ?? cat?.name ?? ui.form.cashback, where].join(' · ')}</small>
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
  // What others still owe back of it (issue #200).
  const owed = openOwed(t.owed ?? [])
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
          {owed > 0 && <span className="tag owed num">{ui.owed.chip(formatCents(owed))}</span>}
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
  // Altri filtri (issue #181): Stato's «Da rivedere» is the ?review=1 the
  // sidebar opens, its «Bozze» (issue #166) and the rest live here.
  const [more, setMore] = useState<More>(noMore)
  const moreValue: More = { ...more, state: review ? 'review' : more.state }
  const changeMore = (m: More) => {
    if ((m.state === 'review') !== review) setParam('review', m.state === 'review' ? '1' : '')
    setMore({ ...m, state: m.state === 'review' ? '' : m.state })
  }
  // A merchant opened from its page (?merchant=) shows its whole history;
  // one picked with the chip follows the period, like an account.
  const openedMerchant = params.get('merchant') ?? ''
  const [pickedMerchant, setPickedMerchant] = useState('')
  const merchant = openedMerchant || pickedMerchant
  const setMerchant = (v: string) => {
    if (openedMerchant) setParam('merchant', '')
    setPickedMerchant(v)
  }
  const merchants = useMerchants().data ?? []
  /** Every filter off at once, in one change of the address. */
  const resetFilters = () => {
    const next = new URLSearchParams(params)
    for (const k of ['account', 'category', 'merchant', 'review']) next.delete(k)
    setParams(next, { replace: true })
    setPicked('')
    setCategory('')
    setKind('')
    setPickedMerchant('')
    setMore(noMore)
  }
  // A quarter or custom budget opens its own dates (?from=&to=, issue #142);
  // picking a period drops them.
  const from = params.get('from') ?? ''
  const to = params.get('to') ?? ''
  const ownRange = from && to ? { from, to } : null
  // A merchant or account opened from its page shows its whole history.
  const range = openedMerchant || opened ? {} : (ownRange ?? periodRange(period))
  // The list asks the server once the text has stopped changing.
  const search = useDebounced(q)
  const amounts = { amount_min: amountCents(more.amountMin), amount_max: amountCents(more.amountMax) }
  const filter: TransactionFilter = {
    ...range, account, category, kind, q: search, merchant, needs_review: review || undefined, draft: more.state === 'draft' || undefined,
    event: more.event, ...amounts, origin: more.origin, only: more.only,
  }
  // Lista, Analisi or Confronta (issue #180), in the address so Back
  // returns to it.
  const view = params.get('view') === 'analysis' ? 'analysis' : params.get('view') === 'compare' ? 'compare' : ''
  const query = useTransactions(filter, 50, view === '')
  const analysisRange = ownRange ?? periodRange(period)
  const analysisFilter = { kind: kind === 'income' ? ('income' as const) : ('expenses' as const), account, category, merchant, event: more.event, ...amounts, origin: more.origin }
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const panelOpen = useTransactionPanel()
  const phone = usePhone()
  const openId = useOpenTransactionId()
  // Several movements picked to put in an event at once (issue #136).
  const [selecting, setSelecting] = useState(false)
  const [chosen, setChosen] = useState<string[]>([])
  const allEvents = useEvents().data ?? []
  const events = allEvents.filter((e) => e.state !== 'ended')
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

  // With no filter, a cashback credited on another day than its expense
  // shows under the expense with its date, not on a day of its own (issue
  // #186). A filter can leave the expense out, so then it stays on its day.
  const plain = !account && !category && !kind && !search && !merchant && !review && !more.state && !more.event && !more.amountMin && !more.amountMax && !more.origin && !more.only
  const days = useMemo(() => groupDays(plain ? foldLateCashbacks(items) : items, account), [items, account, plain])
  const cashbackCat = categories.find((c) => c.system_key === 'cashback')
  /** The row of an expense's late cashback, from the expense alone: the
   * cashback itself may be in another month or page. */
  const lateRow = (e: Transaction): Transaction | null => {
    const c = plain ? lateCashback(e) : null
    if (!c) return null
    const dest = accounts.find((a) => a.id === c.accountId)
    return {
      ...e, id: e.cashback_transaction_id!, date: c.date, amount: c.amount, account_id: c.accountId, category_id: cashbackCat?.id ?? null,
      capital_flow: dest?.kind === 'investment', cashback_of: e.id, merchant_id: null, merchant_name: null, description: ui.form.cashback,
      cashback_bp: null, cashback_account_id: null, cashback_date: null, cashback_transaction_id: null, event_id: null, kind: 'income', owed: [],
    }
  }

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

  // The four filters with a menu: chips on a computer; on a phone, rows of
  // the «Filtri» sheet, and a chip under the search only when set (issue
  // #201).
  const menus: (Parameters<typeof FilterMenu>[0] & { id: string })[] = [
    {
      id: 'account',
      label: ui.tx.account,
      value: account,
      onChange: setAccount,
      placeholder: accounts.length > 6 ? ui.filters.searchAccount : undefined,
      options: [{ value: '', label: ui.tx.all, pinned: true }, ...accounts.map((a) => ({ value: a.id, label: a.name, color: a.color }))],
    },
    { id: 'category', label: ui.tx.category, value: category, onChange: setCategory, placeholder: ui.filters.searchCategory, options: categoryOptions(categories) },
    {
      id: 'kind',
      label: ui.tx.kind,
      value: kind,
      onChange: setKind,
      options: [
        { value: '', label: ui.tx.all, pinned: true },
        { value: 'expense', label: ui.tx.kinds.expense },
        { value: 'income', label: ui.tx.kinds.income },
        { value: 'transfer', label: ui.tx.kinds.transfer },
      ],
    },
    {
      id: 'merchant',
      label: ui.filters.merchant,
      value: merchant,
      onChange: setMerchant,
      placeholder: ui.filters.searchMerchant,
      options: [
        { value: '', label: ui.filters.allMerchants, pinned: true },
        { value: 'none', label: ui.filters.noMerchant, pinned: true },
        ...[...merchants].sort((x, y) => y.transaction_count - x.transaction_count || x.name.localeCompare(y.name)).map((m) => ({ value: m.id, label: m.name, count: m.transaction_count })),
      ],
    },
  ]
  const menu = ({ id, ...m }: (typeof menus)[number], row = false) => <FilterMenu key={id} {...m} row={row} />
  const listOnly = view === ''
  const rangeChip = ownRange && !openedMerchant && !opened && (
    <button type="button" className="chip" onClick={() => dropRange(false)}>
      <span className="muted">{ui.tx.period}:</span> {formatDayMonth(from, Number(to.slice(0, 4)))} – {formatDayMonth(to)} {to.slice(0, 4)} ✕
    </button>
  )
  const sheet = phone && (
    <FilterSheet
      count={menus.filter((m) => m.value).length + moreCount(moreValue, listOnly)}
      onReset={resetFilters}
      done={listOnly && totals ? ui.filters.show(totals.count) : ui.filters.done}
    >
      <div className="frows">{menus.map((m) => menu(m, true))}</div>
      <b className="frows-h">{ui.filters.more}</b>
      <div className="frows">
        {listOnly && (
          <FilterMenu row label={ui.tx.state} value={moreValue.state} onChange={(v) => changeMore({ ...moreValue, state: v as More['state'] })} options={stateOptions()} />
        )}
        <FilterMenu
          row
          label={ui.filters.event}
          value={moreValue.event}
          onChange={(v) => changeMore({ ...moreValue, event: v })}
          placeholder={allEvents.length > 6 ? ui.filters.searchEvent : undefined}
          options={eventOptions(allEvents)}
        />
        <MoreFilters row value={moreValue} onChange={changeMore} events={allEvents} listOnly={listOnly} />
      </div>
    </FilterSheet>
  )

  return (
    <Page
      title={ui.nav.transactions}
      bodyClass="tx-body"
      phone={{
        period: <PeriodBar value={period} onChange={pickPeriod} />,
        // Analisi and Confronta have no search: their Filtri button ends
        // the row of the views instead (issue #203).
        search:
          view === '' ? (
            <div className="tx-search">
              <SearchBox placeholder={ui.actions.searchTransactions} value={q} onChange={setQ} />
              {sheet}
            </div>
          ) : undefined,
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
        <div className="tx-viewrow">
          <div className="seg tx-views" role="group">
            {(['', 'analysis', 'compare'] as const).map((v) => (
              <button type="button" key={v} aria-pressed={view === v} onClick={() => setParam('view', v, false)}>
                {ui.analysis.views[v === '' ? 'list' : v]}
              </button>
            ))}
          </div>
          {view !== '' && sheet}
        </div>
        {phone ? (
          <div className="tx-active">
            {menus.filter((m) => m.value).map((m) => menu(m))}
            <MoreChips value={moreValue} onChange={changeMore} events={allEvents} listOnly={listOnly} />
            {rangeChip}
          </div>
        ) : (
          <>
            {menus.map((m) => menu(m))}
            <MoreFilters value={moreValue} onChange={changeMore} events={allEvents} listOnly={listOnly} />
            <MoreChips value={moreValue} onChange={changeMore} events={allEvents} listOnly={listOnly} />
            {rangeChip}
          </>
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
                <Fragment key={t.id}>
                  <TxRow
                    t={t}
                    accounts={accounts}
                    categories={categories}
                    selected={selecting ? chosen.includes(t.id) : openId === (t.transfer_id ?? t.id)}
                    onOpen={() => open(t)}
                    asLeg={!!account}
                  />
                  {(() => {
                    const late = lateRow(t)
                    return late && <CashbackRow t={late} of={t} accounts={accounts} categories={categories} selected={openId === t.id} onOpen={() => open(t)} nested />
                  })()}
                </Fragment>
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
