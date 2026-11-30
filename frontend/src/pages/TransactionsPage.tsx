import { useMemo, useState, type CSSProperties } from 'react'
import { useSearchParams } from 'react-router'
import { ArrowLeftRight, ArrowRight, CircleAlert, Plus } from 'lucide-react'
import { useAccounts, useCategories, useMerchants, useTransactions, type TransactionFilter } from '../api/queries'
import type { Account, Category, Transaction } from '../api/types'
import { CategoryPill, Tinted, categoryColor } from '../components/CategoryPill'
import { Money } from '../components/Money'
import { PeriodPicker, periodRange, usePeriod } from '../components/period'
import { SearchBox } from '../components/Shell'
import { it } from '../i18n/it'
import { formatDayHeading, today } from '../lib/dates'
import { formatCents } from '../lib/money'
import { Page, useOpenTransactionId, useTransactionPanel } from './panels'
import '../styles/transactions.css'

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

function accountName(accounts: Account[], id: string) {
  return accounts.find((a) => a.id === id)?.name ?? ''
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
        {accountName(accounts, tr.from_account_id)} <ArrowRight /> {accountName(accounts, tr.to_account_id)}
      </span>
    )
    subtitle = (
      <>
        {it.tx.transfer}
        {tr.fee > 0 && (
          <>
            {' · '}
            {it.tx.feeLabel} <span className="num">{formatCents(tr.fee)}</span>
          </>
        )}
        {tr.note && ` · ${tr.note}`}
      </>
    )
    pill = <span className="pill plain">{it.tx.transfer}</span>
    where = asLeg ? accountName(accounts, t.account_id) : it.tx.twoAccounts
    amount = asLeg ? <Money cents={t.amount} sign={t.amount > 0} tone="income" /> : <Money cents={tr.amount} tone="plain" />
  } else {
    icon = cat ? (
      <Tinted color={categoryColor(cat, categories)} icon={cat.icon} />
    ) : (
      <span className="ic" style={{ '--c': '#94a3b8' } as CSSProperties}>
        <CircleAlert />
      </span>
    )
    title = t.merchant_name || t.description || it.tx.uncategorised
    subtitle = t.merchant_name ? t.description || t.note : t.note
    pill = cat ? <CategoryPill category={cat} all={categories} /> : <span className="pill plain">{it.tx.pickCategory}</span>
    where = accountName(accounts, t.account_id)
    amount = <Money cents={t.amount} sign={t.amount > 0} tone="income" />
  }
  return (
    <button type="button" className={`tx ${selected ? 'selected' : ''}`} onClick={onOpen} aria-current={selected}>
      {icon}
      <span className="tx-main">
        <b>
          <span className="tx-title">{title}</span>
          {t.needs_review && <span className="tag review">{it.tx.toReview}</span>}
        </b>
        {subtitle && <small className="d-only">{subtitle}</small>}
        <small className="m-only">{tr ? subtitle : [cat?.name ?? it.tx.uncategorised, where].join(' · ')}</small>
      </span>
      <span className="tx-cat">{pill}</span>
      <span className="tx-acc muted">{where}</span>
      <span className="tx-amt strong">{amount}</span>
    </button>
  )
}

export function TransactionsPage() {
  const [params, setParams] = useSearchParams()
  const { period, setPeriod } = usePeriod()
  const [account, setAccount] = useState(params.get('account') ?? '')
  const [category, setCategory] = useState('')
  const [kind, setKind] = useState('')
  const q = params.get('q') ?? ''
  const review = params.get('review') === '1'
  const merchant = params.get('merchant') ?? ''
  const merchantName = useMerchants().data?.find((m) => m.id === merchant)?.name
  // A merchant or account opened from its page shows its whole history.
  const range = merchant || params.get('account') ? {} : periodRange(period)
  const filter: TransactionFilter = { ...range, account, category, kind, q, merchant, needs_review: review || undefined }
  const query = useTransactions(filter)
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const open = useTransactionPanel()
  const openId = useOpenTransactionId()
  const items = useMemo(() => query.data?.pages.flatMap((p) => p.items) ?? [], [query.data])
  const totals = query.data?.pages[0]?.totals

  const days = useMemo(() => {
    const out: { date: string; items: Transaction[]; total: number }[] = []
    for (const t of items) {
      let d = out[out.length - 1]
      if (!d || d.date !== t.date) {
        d = { date: t.date, items: [], total: 0 }
        out.push(d)
      }
      d.items.push(t)
      if (!t.transfer_id || account) d.total += t.amount
    }
    return out
  }, [items, account])

  const now = today()
  const setQ = (v: string) => {
    const next = new URLSearchParams(params)
    if (v) next.set('q', v)
    else next.delete('q')
    setParams(next, { replace: true })
  }

  return (
    <Page
      title={it.nav.transactions}
      bodyClass="tx-body"
      actions={
        <>
          <SearchBox placeholder={it.actions.searchTransactions} value={q} onChange={setQ} />
          <PeriodPicker value={period} onChange={setPeriod} />
          <button type="button" className="btn dark new-tx" onClick={() => open(null)}>
            <Plus />
            {it.actions.newTransaction}
          </button>
        </>
      }
    >
      <div className="tx-filters">
        <Chip
          label={it.tx.account}
          value={account}
          onChange={setAccount}
          options={[['', it.tx.all], ...accounts.map((a): [string, string] => [a.id, a.name])]}
        />
        <Chip
          label={it.tx.category}
          value={category}
          onChange={setCategory}
          options={[
            ['', it.tx.allF],
            ['none', it.tx.uncategorised],
            ...categories.map((c): [string, string] => [c.id, (c.parent_id ? '· ' : '') + c.name]),
          ]}
        />
        <Chip
          label={it.tx.kind}
          value={kind}
          onChange={setKind}
          options={[['', it.tx.all], ['expense', it.tx.kinds.expense], ['income', it.tx.kinds.income], ['transfer', it.tx.kinds.transfer]]}
        />
        {merchant && (
          <button type="button" className="chip" onClick={() => setParams({})}>
            <span className="muted">{it.form.merchant}:</span> {merchantName} ✕
          </button>
        )}
        {review && (
          <button type="button" className="chip" onClick={() => setParams({})}>
            <span className="tag review">{it.tx.toReview}</span> ✕
          </button>
        )}
        {totals && (
          <span className="tx-totals muted">
            {it.tx.count(totals.count)} · <span className="up num">{formatCents(totals.income, { sign: true })}</span> ·{' '}
            <span className="num">{formatCents(-totals.expenses)}</span>
          </span>
        )}
      </div>
      <div className="card tx-list">
        {days.length === 0 && !query.isLoading && <div className="empty">{it.tx.none}</div>}
        {days.map((d) => (
          <section key={d.date} className="tx-day">
            <header>
              <span>{d.date === now ? `${it.tx.today} · ${formatDayHeading(d.date).toLowerCase()}` : formatDayHeading(d.date)}</span>
              <span className={`num ${d.total > 0 ? 'up' : ''}`}>{d.total !== 0 ? formatCents(d.total, { sign: d.total > 0 }) : ''}</span>
            </header>
            {d.items.map((t) => (
              <TxRow
                key={t.id}
                t={t}
                accounts={accounts}
                categories={categories}
                selected={openId === (t.transfer_id ?? t.id)}
                onOpen={() => open(t)}
                asLeg={!!account}
              />
            ))}
          </section>
        ))}
        {query.hasNextPage && (
          <button type="button" className="btn ghost more" onClick={() => query.fetchNextPage()} disabled={query.isFetchingNextPage}>
            {it.actions.loadMore}
          </button>
        )}
      </div>
    </Page>
  )
}
