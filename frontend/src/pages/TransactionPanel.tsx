import { useEffect, useRef, useState, type CSSProperties, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { ArrowDown, ArrowLeftRight, CopyPlus, Minus, Plus, Trash2, X } from 'lucide-react'
import { ApiError, toApiError } from '../api/client'
import { useAccounts, useCategories, useEvents, useMerchants, useOwed, useTransactions, useWrite, writes } from '../api/queries'
import type { Account, Transaction } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { CategoryInput } from '../components/CategoryInput'
import { useConfirm } from '../components/Confirm'
import { MerchantInput } from '../components/MerchantInput'
import { modKey } from '../components/Shortcuts'
import { categoryFromMerchant } from '../lib/merchants'
import { Panel } from '../components/Shell'
import { fieldText, formErrorText, ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { movementName } from '../lib/movements'
import { cashbackCents } from '../lib/cashback'
import { formatDayMonth, formatLong, today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'
import { splitParts, type PartDraft } from '../lib/splits'
import { matchingShares, owedRows, saveThenLink, type OwedDraft } from '../lib/owed'
import { OwedBox, PersonDot } from './owed/OwedBox'
import { DateField } from '../components/DateField'

type Kind = 'expense' | 'income' | 'transfer'

export interface Preset {
  kind?: Kind
  account?: string
  to?: string
  date?: string
  /** The movement a new one starts as a copy of (issue #268). */
  copy?: Transaction
}

/** "1,5" (per cent) as basis points, 1 to 10000; null when it is not one. */
export function parsePercent(text: string): number | null {
  const n = Number(text.trim().replace(',', '.'))
  if (!text.trim() || !Number.isFinite(n)) return null
  const bp = Math.round(n * 100)
  return bp >= 1 && bp <= 10000 ? bp : null
}

/** Basis points as the percentage typed in the field: 150 → "1,5". */
export function percentText(bp: number): string {
  return (bp / 100).toLocaleString(ui.format.locale, { maximumFractionDigits: 2, useGrouping: false })
}

function amountText(cents: number): string {
  return formatCents(Math.abs(cents))
}

/** The active accounts; with all (archived included), also the archived one
 * already chosen, so editing on an archived account keeps it. */
export function AccountSelect({ id, value, onChange, accounts, all, exclude, none }: {
  id: string
  value: string
  onChange: (v: string) => void
  accounts: Account[]
  all?: Account[]
  exclude?: string
  /** The label of a choosable empty value (a draft's "no account"). */
  none?: string
}) {
  const kept = accounts.some((a) => a.id === value) ? undefined : all?.find((a) => a.id === value)
  return (
    <select id={id} className="input" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="" disabled={!none}>
        {none ?? '—'}
      </option>
      {(kept ? [...accounts, kept] : accounts)
        .filter((a) => a.id !== exclude)
        .map((a) => (
          <option key={a.id} value={a.id}>
            {a.name}
          </option>
        ))}
    </select>
  )
}

function Field({ label, htmlFor, error, children }: { label: string; htmlFor: string; error?: string; children: ReactNode }) {
  return (
    <div className="field">
      <label htmlFor={htmlFor}>{label}</label>
      {children}
      {error && <span className="field-error">{error}</span>}
    </div>
  )
}

/** The movement panel. onAnother opens a new one after saving, for
 * Ctrl+Shift+Enter (issue #234); onDuplicate opens a new one filled in as
 * the movement on screen (issue #268). */
export function TransactionPanel({ tx, preset, onClose, onAnother, onDuplicate }: {
  tx: Transaction | null
  preset?: Preset
  onClose: () => void
  onAnother?: (p: Preset) => void
  onDuplicate?: () => void
}) {
  const accounts = useAccounts().data ?? []
  const allAccounts = useAccounts(true).data ?? accounts
  const categories = useCategories().data ?? []
  const merchants = useMerchants().data ?? []
  const events = useEvents(true).data ?? []
  const tr = tx?.transfer ?? null
  // A part opens its whole split (issue #140).
  const sp = tx?.split ?? null
  const editing = tx !== null
  // What the fields start from: the movement on screen, or the one a new
  // movement copies (issue #268). A copy leaves out what belongs to that
  // one day: its date, its event, the cashback's date and the shares owed.
  const copy = tx ? undefined : preset?.copy
  const src = tx ?? copy
  const srcTr = src?.transfer
  const srcSp = src?.split
  // A copy does not go on an archived account: it is left to be chosen.
  const open = (id: string | null | undefined) => (id && !(copy && allAccounts.find((a) => a.id === id)?.archived) ? id : '')
  const initialKind: Kind = srcTr ? 'transfer' : src ? (src.amount < 0 ? 'expense' : 'income') : preset?.kind ?? 'expense'

  const [kind, setKind] = useState<Kind>(initialKind)
  // A draft (issue #166): only an income or an expense, not a split.
  const [draft, setDraft] = useState(src?.draft ?? false)
  const [account, setAccount] = useState(open(srcTr?.from_account_id ?? src?.account_id ?? preset?.account))
  const [to, setTo] = useState(open(srcTr?.to_account_id ?? preset?.to))
  const [amount, setAmount] = useState(srcTr ? amountText(srcTr.amount) : srcSp ? amountText(srcSp.amount) : src ? amountText(src.amount) : '')
  const [date, setDate] = useState(tr?.date ?? tx?.date ?? preset?.date ?? today())
  const [description, setDescription] = useState(srcSp ? srcSp.description : src && !srcTr ? src.description : '')
  const [category, setCategory] = useState(src?.category_id ?? '')
  const [merchant, setMerchant] = useState(srcSp ? srcSp.merchant_name ?? '' : src?.merchant_name ?? '')
  const [note, setNote] = useState(srcTr?.note ?? srcSp?.note ?? src?.note ?? '')
  // Naming a known merchant fills an empty category with its last one
  // (issue #155); a transfer or a split has no single category to fill.
  const [filled, setFilled] = useState('')
  const pickMerchant = (name: string) => {
    setMerchant(name)
    if (kind === 'transfer' || splitting) return
    const next = categoryFromMerchant(name, category, merchants, categories, filled)
    if (next !== category) setFilled(next)
    setCategory(next)
  }
  const [capital, setCapital] = useState(src?.capital_flow ?? false)
  const [feeCost, setFeeCost] = useState(open(src?.fee_cost_account_id))
  const [cashbackOn, setCashbackOn] = useState(src?.cashback_bp != null)
  const [cashbackPct, setCashbackPct] = useState(src?.cashback_bp != null ? percentText(src.cashback_bp) : '')
  const [cashbackTo, setCashbackTo] = useState(open(src?.cashback_account_id))
  // The day the cashback comes in, empty for the expense's own (issue #186).
  const [cashbackDate, setCashbackDate] = useState(tx?.cashback_date ?? '')
  const [event, setEvent] = useState(sp ? sp.event_id ?? '' : tx?.event_id ?? '')
  const [splitting, setSplitting] = useState(!!srcSp)
  const [parts, setParts] = useState<PartDraft[]>(
    srcSp ? srcSp.parts.map((p) => ({ category: p.category_id ?? '', amount: amountText(p.amount) })) : [{ category: src?.category_id ?? '', amount: '' }, { category: '', amount: '' }],
  )
  const [fee, setFee] = useState(srcTr && srcTr.fee > 0 ? amountText(srcTr.fee) : '')
  const [payer, setPayer] = useState<'from' | 'to'>(srcTr && srcTr.fee_account_id === srcTr.to_account_id ? 'to' : 'from')
  const [costOf, setCostOf] = useState<'from' | 'to'>(srcTr && srcTr.fee_cost_account_id === srcTr.from_account_id ? 'from' : 'to')
  // Who owes back a part of the expense (issue #200): the open shares are
  // typed again, the received or let go ones stay as they are.
  const openShares = tx?.owed?.filter((s) => s.status === 'open') ?? []
  const closedShares = tx?.owed?.filter((s) => s.status !== 'open') ?? []
  const [owing, setOwing] = useState(openShares.length > 0)
  const [owedDrafts, setOwedDrafts] = useState<OwedDraft[]>(
    openShares.length > 0 ? openShares.map((s) => ({ person: s.person, amount: amountText(s.amount) })) : [{ person: '', amount: '' }],
  )
  const [owedBad, setOwedBad] = useState<number[]>([])
  const owedList = useOwed().data
  const typedCents = parseEuro(amount)
  const linkable =
    kind === 'income' && (!tx || tx.draft) && typedCents ? matchingShares(owedList?.items ?? [], Math.abs(typedCents), date || today()) : []
  // A new income may be a share someone owed back: picked, it becomes its
  // refund once saved.
  const [linkShare, setLinkShare] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  // A new movement once it is created, if linking it to a share then
  // failed: saving again must not create it twice (issue #219).
  const [created, setCreated] = useState<Transaction | null>(null)
  const [local, setLocal] = useState<Record<string, string>>({})
  // A new movement starts on the first account once the list arrives.
  // Only once: a draft may then be left without one (issue #166), and a
  // draft saved without one opens without; so does a copy.
  const [autoAccount, setAutoAccount] = useState(!tx?.draft && !copy)
  useEffect(() => {
    if (!autoAccount || !accounts[0]) return
    if (!account) setAccount(accounts[0].id)
    setAutoAccount(false)
  }, [autoAccount, account, accounts])

  const save = useWrite(async () => {
    const cents = parseEuro(amount)
    const feeCents = fee.trim() === '' ? 0 : parseEuro(fee)
    const bad: Record<string, string> = {}
    if (cents === null || cents === 0) bad.amount = fieldText('invalid')
    if (feeCents === null || (feeCents ?? 0) < 0) bad.fee = fieldText('invalid')
    const asDraft = draft && kind !== 'transfer'
    if (!account && !asDraft) bad.account = fieldText('required')
    if (kind === 'transfer' && !to) bad.to = fieldText('required')
    const feesCat = categories.find((c) => c.system_key === 'investment_fees')
    // What is not on screen is not saved (issue #255): a split or shares
    // turned on before the account or the category that rule them out.
    const splitNow = splitting && (!!sp || canSplit)
    if (kind !== 'transfer' && !splitNow && feesCat && category === feesCat.id && !feeCost) bad.feeCost = fieldText('required')
    const withCashback = kind === 'expense' && !splitNow && !asDraft && allAccounts.find((a) => a.id === account)?.kind === 'cash' && cashbackOn
    const bp = parsePercent(cashbackPct)
    if (withCashback && bp === null) bad.cashbackPct = fieldText('invalid')
    if (withCashback && !cashbackTo) bad.cashbackTo = fieldText('required')
    if (withCashback && cashbackDate && date && cashbackDate < date) bad.cashbackDate = fieldText('cashback_before_expense')
    if (!date) bad.date = fieldText('required')
    const oweNow = owing && canOwe
    const owedParsed = oweNow ? owedRows(owedDrafts) : null
    setOwedBad(owedParsed && !owedParsed.ok ? owedParsed.bad : [])
    if (owedParsed && !owedParsed.ok) bad.owed = fieldText('invalid')
    else if (owedParsed?.ok && cents !== null && owedParsed.items.reduce((n, o) => n + o.amount, 0) + closedShares.reduce((n, o) => n + o.amount, 0) > Math.abs(cents))
      bad.owed = ui.owed.over
    setLocal(bad)
    if (Object.keys(bad).length > 0) throw new ApiError(422, 'validation_failed', '')
    const abs = Math.abs(cents!)
    if (kind === 'transfer') {
      const fromAcc = allAccounts.find((a) => a.id === account)
      const toAcc = allAccounts.find((a) => a.id === to)
      const bothInvest = fromAcc?.kind === 'investment' && toAcc?.kind === 'investment'
      const body = {
        from_account_id: account,
        to_account_id: to,
        date,
        amount: abs,
        fee: feeCents ?? 0,
        fee_account_id: payer === 'from' ? account : to,
        fee_cost_account_id: bothInvest ? (costOf === 'from' ? account : to) : null,
        note,
      }
      return tr ? writes.updateTransfer({ id: tr.id, ...body }) : writes.createTransfer(body)
    }
    if (splitNow) {
      const r = splitParts(abs, parts)
      if (!r.ok) {
        setLocal({ split: ui.form.splitNotReady })
        throw new ApiError(422, 'validation_failed', '')
      }
      const body = {
        account_id: account,
        date,
        description,
        note,
        event_id: event || null,
        ...(merchant.trim() ? { merchant: merchant.trim() } : { merchant_id: null }),
        parts: parts.map((p, i) => ({ category_id: p.category || null, amount: -r.cents[i]! })),
      }
      if (sp) return writes.updateSplit({ id: sp.id, ...body })
      // A movement turned into a split: the server swaps them in one step.
      return writes.createSplit(tx ? { ...body, replaces: tx.id } : body)
    }
    const invest = allAccounts.find((a) => a.id === account)?.kind === 'investment'
    const fees = categories.find((c) => c.system_key === 'investment_fees')
    const isCost = !invest && !!fees && category === fees.id
    const body = {
      account_id: account || null,
      date,
      amount: kind === 'expense' ? -abs : abs,
      description,
      category_id: category || null,
      note,
      needs_review: false,
      draft: asDraft,
      capital_flow: invest && capital,
      fee_cost_account_id: isCost ? feeCost || null : null,
      cashback_bp: withCashback ? bp : null,
      cashback_account_id: withCashback ? cashbackTo : null,
      cashback_date: withCashback && cashbackDate ? cashbackDate : null,
      // Only an income or expense of a cash account, not a management cost, can be in an event (issue #136).
      event_id: account && !invest && !isCost ? event || null : null,
      ...(merchant.trim() ? { merchant: merchant.trim() } : { merchant_id: null }),
      ...(owedParsed?.ok ? { owed: owedParsed.items } : openShares.length > 0 ? { owed: [] } : {}),
    }
    const share = kind === 'income' && !asDraft ? linkable.find((i) => i.id === linkShare) : undefined
    return saveThenLink(
      tx ?? created,
      { create: () => writes.createTransaction(body), update: (id) => writes.updateTransaction({ id, ...body }) },
      share ? (saved) => writes.linkOwed({ id: share.id, transaction_id: saved.id }) : null,
      setCreated,
    )
  })
  const remove = useWrite(async () => (tr ? writes.deleteTransfer(tr.id) : sp ? writes.deleteSplit(sp.id) : writes.deleteTransaction(tx!.id)))
  const ask = useConfirm()
  const confirmRemove = async () => {
    const day = tx ? formatLong(tx.date) : ''
    const ok = await ask(
      tr
        ? {
            title: ui.confirm.transfer,
            body: ui.confirm.transferBody(accountName(allAccounts, tr.from_account_id), accountName(allAccounts, tr.to_account_id), formatCents(tr.amount), day),
          }
        : {
            title: ui.confirm.movement,
            body: [
              sp
                ? ui.confirm.movementBody(movementName(sp, ui.tx.split), formatCents(sp.amount), day, accountName(allAccounts, sp.account_id))
                : ui.confirm.movementBody(movementName(tx!), formatCents(tx!.amount), day, accountName(allAccounts, tx!.account_id)),
              sp ? ui.form.splitDeletesParts : '',
              tx!.cashback_transaction_id ? ui.confirm.withCashback : '',
            ].join(' '),
          },
    )
    if (ok) remove.mutate(undefined, { onSuccess: onClose })
  }

  // Ctrl+Shift+Enter on a new movement: after saving, another one on the
  // same account and day (issue #234).
  const another = useRef(false)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    const next = another.current && !editing && onAnother ? { kind, account, to, date } : null
    another.current = false
    save.mutate(undefined, {
      onSuccess: () => (next ? onAnother!(next) : onClose()),
      onError: (err) => setError(toApiError(err)),
    })
  }
  /** Ctrl+Enter (⌘+Enter on a Mac) saves from any field. */
  const saveKeys = (e: KeyboardEvent<HTMLFormElement>) => {
    if (e.key !== 'Enter' || !(e.ctrlKey || e.metaKey) || e.altKey) return
    e.preventDefault()
    if (save.isPending) return
    another.current = e.shiftKey
    e.currentTarget.requestSubmit()
    another.current = false // also when a date kept the form from submitting
  }
  // Ctrl+D (⌘D on a Mac, where Ctrl+D deletes a letter) duplicates the
  // movement on screen (issue #268), wherever the focus is: opening a
  // movement leaves it on its row.
  const dup = useRef(onDuplicate)
  useEffect(() => {
    dup.current = onDuplicate
  })
  useEffect(() => {
    if (!editing) return
    const key = (e: globalThis.KeyboardEvent) => {
      if (e.key.toLowerCase() !== 'd' || !(modKey === '⌘' ? e.metaKey : e.ctrlKey) || e.altKey || e.shiftKey || e.defaultPrevented) return
      if (!dup.current || document.querySelector('.scrim')) return
      e.preventDefault()
      dup.current()
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [editing])
  // A copy starts with its amount selected: typing replaces it.
  const amountInput = useRef<HTMLInputElement>(null)
  const copying = !!copy
  useEffect(() => {
    if (copying) amountInput.current?.select()
  }, [copying])
  const fieldErr = (name: string) => local[name] ?? (error?.fieldCode(name) ? fieldText(error.fieldCode(name)) : undefined)

  const fromAcc = allAccounts.find((a) => a.id === account)
  const toAcc = allAccounts.find((a) => a.id === to)
  const bothInvest = fromAcc?.kind === 'investment' && toAcc?.kind === 'investment'
  const cat = categories.find((c) => c.id === category)
  const cashAccount = fromAcc?.kind === 'cash'
  const isCost = cashAccount && cat?.system_key === 'investment_fees'
  const investments = accounts.filter((a) => a.kind === 'investment')
  // Cashback (issue #110): on an expense of a cash account; the last
  // expense with a cashback of the same account gives its defaults.
  const isDraft = draft && kind !== 'transfer'
  const canCashback = kind === 'expense' && cashAccount && !tr && !isDraft
  // A payment split into several expenses (issue #140): an expense of a
  // cash account; one already split stays a split.
  // Not a management cost, nor a movement with a cashback: the split could
  // not keep them.
  const canSplit = kind === 'expense' && cashAccount && !tr && !isCost && !isDraft && !(tx && !sp && tx.cashback_bp != null) && !owing && closedShares.length === 0
  // Shares others owe back (issue #200): a plain expense, not a part, a
  // management cost or money taken out of an investment.
  const canOwe = kind === 'expense' && !tr && !sp && !isDraft && !isCost && !(fromAcc?.kind === 'investment' && capital) && !splitting
  const paid = parseEuro(amount)
  const splitLeft = splitParts(paid !== null ? Math.abs(paid) : 0, parts).left
  const setPart = (i: number, change: Partial<PartDraft>) => setParts(parts.map((p, j) => (j === i ? { ...p, ...change } : p)))
  const lastCashback = useTransactions({ account, cashback: true }, 1, canCashback && !!account).data?.pages[0]?.items[0]
  const cashbackBP = parsePercent(cashbackPct)
  const cents = parseEuro(amount)
  // The form takes the amount without its sign: as an expense, it is negative.
  const cashbackDue = cashbackBP !== null && cents ? cashbackCents(-Math.abs(cents), cashbackBP) : null
  const cashbackDest = allAccounts.find((a) => a.id === cashbackTo)
  const toggleCashback = (on: boolean) => {
    setCashbackOn(on)
    if (on && !cashbackPct && lastCashback?.cashback_bp) setCashbackPct(percentText(lastCashback.cashback_bp))
    if (on && !cashbackTo) setCashbackTo(lastCashback?.cashback_account_id ?? account)
  }
  // The fields with a place for their error on this form.
  const slots =
    kind === 'transfer'
      ? ['from_account_id', 'to_account_id', 'amount', 'date', 'fee', 'fee_account_id', 'note', ...(bothInvest ? ['fee_cost_account_id'] : [])]
      : ['amount', 'account_id', 'date', 'capital_flow', 'merchant', 'category_id', 'fee_cost_account_id', 'cashback_bp', 'cashback_account_id', 'cashback_date', 'event_id', 'description', 'note', 'owed']
  const general = formErrorText(error, slots)

  const title = kind === 'transfer' && tr ? ui.form.transfer : editing ? ui.form.editTransaction : ui.form.newTransaction
  const icon = !editing ? (
      <span className="ic" style={{ '--c': '#64748b' } as CSSProperties}>
        <Plus />
      </span>
    ) : kind === 'transfer' ? (
      <span className="ic" style={{ '--c': '#d97706' } as CSSProperties}>
        <ArrowLeftRight />
      </span>
    ) : (
      <Tinted color={cat ? categoryColor(cat, categories) : '#94a3b8'} icon={cat?.icon ?? 'tag'} />
    )

  return (
    <form className="panel-form" onSubmit={submit} onKeyDown={saveKeys} noValidate>
      <Panel
        title={title}
        icon={icon}
        action={
          editing && onDuplicate ? (
            <button type="button" className="icon-btn" aria-label={ui.actions.duplicate} title={`${ui.actions.duplicate} (${modKey === '⌘' ? '⌘D' : 'Ctrl+D'})`} onClick={onDuplicate}>
              <CopyPlus />
            </button>
          ) : undefined
        }
        onClose={onClose}
        footer={
          <>
            {editing ? (
              <button
                type="button"
                className="btn danger"
                onClick={confirmRemove}
              >
                <Trash2 />
                {ui.actions.delete}
              </button>
            ) : (
              <span className="panel-hint">{isDraft ? ui.form.hintDraft : kind === 'expense' ? ui.form.hintExpense : kind === 'income' ? ui.form.hintIncome : ''}</span>
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {isDraft ? ui.form.saveDraft : editing ? ui.actions.saveChanges : kind === 'transfer' ? ui.actions.save : ui.form.saveTransaction}
            </button>
          </>
        }
      >
        {!tr && !sp && (
          <div className="seg wide" role="group">
            {(['expense', 'income', 'transfer'] as Kind[])
              .filter((k) => !editing || k !== 'transfer')
              .map((k) => (
                <button type="button" key={k} aria-pressed={k === kind} onClick={() => setKind(k)}>
                  {k === 'expense' ? <Minus /> : k === 'income' ? <Plus /> : <ArrowLeftRight />}
                  {k === 'expense' ? ui.form.expense : k === 'income' ? ui.form.income : ui.form.transfer}
                </button>
              ))}
          </div>
        )}
        {kind !== 'transfer' && !sp && (
          <label className="toggle-row draft-row">
            <input type="checkbox" role="switch" className="switch" checked={draft} onChange={(e) => setDraft(e.target.checked)} />
            <span>
              <b>{ui.form.draft}</b>
              <small className="muted">{ui.form.draftHelp}</small>
            </span>
          </label>
        )}
        {general && <div className="form-error">{general}</div>}

        {kind === 'transfer' ? (
          <>
            <Field label={ui.form.from} htmlFor="tp-from" error={fieldErr('from_account_id') ?? local.account}>
              <AccountSelect id="tp-from" value={account} onChange={setAccount} accounts={accounts} all={allAccounts} exclude={to} />
            </Field>
            <div className="swap" aria-hidden>
              <ArrowDown />
            </div>
            <Field label={ui.form.to} htmlFor="tp-to" error={fieldErr('to_account_id') ?? local.to}>
              <AccountSelect id="tp-to" value={to} onChange={setTo} accounts={accounts} all={allAccounts} exclude={account} />
            </Field>
            <div className="row2">
              <Field label={ui.form.amount} htmlFor="tp-amount" error={fieldErr('amount')}>
                <input ref={amountInput} id="tp-amount" className="input num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="0,00"
                  autoFocus={!editing} />
              </Field>
              <Field label={ui.form.date} htmlFor="tp-date" error={fieldErr('date')}>
                <DateField id="tp-date" value={date} onChange={setDate} required />
              </Field>
            </div>
            <div className="row2">
              <Field label={ui.form.fee} htmlFor="tp-fee" error={fieldErr('fee')}>
                <input id="tp-fee" className="input num" inputMode="decimal" value={fee} onChange={(e) => setFee(e.target.value)} placeholder="0,00" />
              </Field>
              <Field label={ui.form.paidBy} htmlFor="tp-payer" error={fieldErr('fee_account_id')}>
                <select id="tp-payer" className="input" value={payer} onChange={(e) => setPayer(e.target.value as 'from' | 'to')}>
                  <option value="from">{fromAcc?.name ?? ui.form.from}</option>
                  <option value="to">{toAcc?.name ?? ui.form.to}</option>
                </select>
              </Field>
            </div>
            {bothInvest && (
              <Field label={ui.form.feeCostOf} htmlFor="tp-cost" error={fieldErr('fee_cost_account_id')}>
                <select id="tp-cost" className="input" value={costOf} onChange={(e) => setCostOf(e.target.value as 'from' | 'to')}>
                  <option value="to">{toAcc?.name}</option>
                  <option value="from">{fromAcc?.name}</option>
                </select>
              </Field>
            )}
            <Field label={ui.form.note} htmlFor="tp-note" error={fieldErr('note')}>
              <input id="tp-note" className="input" value={note} onChange={(e) => setNote(e.target.value)} />
            </Field>
            <div className="note-box">{ui.form.transferHelp}</div>
          </>
        ) : (
          <>
            <Field label={ui.form.amount} htmlFor="tp-amount" error={fieldErr('amount')}>
              <input ref={amountInput} id="tp-amount" className="input num big-amount" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)}
                placeholder="0,00 €" autoFocus={!editing} />
            </Field>
            <div className="row2">
              <Field label={isDraft ? ui.form.accountOptional : ui.form.account} htmlFor="tp-account" error={fieldErr('account_id') ?? local.account}>
                <AccountSelect id="tp-account" value={account} onChange={setAccount} accounts={sp ? accounts.filter((a) => a.kind === 'cash') : accounts} all={allAccounts}
                  none={isDraft ? ui.tx.noAccount : undefined} />
              </Field>
              <Field label={ui.form.date} htmlFor="tp-date" error={fieldErr('date')}>
                <DateField id="tp-date" value={date} onChange={setDate} required />
              </Field>
            </div>
            {fromAcc?.kind === 'investment' && (
              <label className="toggle-row capital-row">
                <input type="checkbox" role="switch" className="switch" checked={capital} onChange={(e) => setCapital(e.target.checked)} />
                <span>
                  <b>{kind === 'expense' ? ui.form.capitalOut : ui.form.capitalIn}</b>
                  <small className="muted">{kind === 'expense' ? ui.form.capitalOutHelp : ui.form.capitalInHelp}</small>
                  {fieldErr('capital_flow') && <span className="field-error">{fieldErr('capital_flow')}</span>}
                </span>
              </label>
            )}
            <Field label={ui.form.merchant} htmlFor="tp-merchant" error={fieldErr('merchant')}>
              <MerchantInput id="tp-merchant" value={merchant} onChange={pickMerchant} merchants={merchants} />
            </Field>
            {canSplit && (
              <label className="toggle-row">
                <input type="checkbox" role="switch" className="switch" checked={splitting} disabled={!!sp} onChange={(e) => setSplitting(e.target.checked)} />
                <span>
                  <b>{ui.form.split}</b>
                  <small className="muted">{ui.form.splitHelp}</small>
                </span>
              </label>
            )}
            {canSplit && splitting ? (
              <div className="split-box">
                {parts.map((p, i) => (
                  <div key={i} className="split-part">
                    <CategoryInput id={`tp-part-${i}`} value={p.category} onChange={(v) => setPart(i, { category: v })} categories={categories} required />
                    <input className="input num" inputMode="decimal" aria-label={ui.form.amount} placeholder="0,00" value={p.amount}
                      onChange={(e) => setPart(i, { amount: e.target.value })} />
                    <button type="button" className="icon-btn" aria-label={ui.form.removePart} disabled={parts.length <= 2}
                      onClick={() => setParts(parts.filter((_, j) => j !== i))}>
                      <X />
                    </button>
                  </div>
                ))}
                <button type="button" className="split-add" onClick={() => setParts([...parts, { category: '', amount: splitLeft > 0 ? formatCents(splitLeft) : '' }])}>
                  <Plus />
                  {ui.form.addPart}
                </button>
                <div className={`split-left ${splitLeft === 0 ? 'up' : 'down'}`}>
                  <span className="muted">{ui.form.toAssign}</span>
                  <span className="num">{splitLeft === 0 ? ui.form.allAssigned : formatCents(splitLeft)}</span>
                </div>
                {local.split && <span className="field-error">{local.split}</span>}
              </div>
            ) : (
              <>
              <Field label={ui.form.category} htmlFor="tp-cat" error={fieldErr('category_id')}>
                <CategoryInput
                  id="tp-cat"
                  value={category}
                  onChange={(v) => {
                    setCategory(v)
                    setFilled('')
                    if (!feeCost && investments[0]) setFeeCost(investments[0].id)
                  }}
                  categories={categories}
                  withFees={cashAccount}
                />
              </Field>
              {isCost && (
                <Field label={ui.form.costOf} htmlFor="tp-costof" error={fieldErr('fee_cost_account_id') ?? local.feeCost}>
                  <AccountSelect id="tp-costof" value={feeCost} onChange={setFeeCost} accounts={investments} all={allAccounts} />
                  <small className="muted field-help">{ui.form.costOfHelp}</small>
                </Field>
              )}
              {canCashback && (
                <>
                  <label className="toggle-row">
                    <input type="checkbox" role="switch" className="switch" checked={cashbackOn} onChange={(e) => toggleCashback(e.target.checked)} />
                    <span>
                      <b>{ui.form.cashback}</b>
                      <small className="muted">{ui.form.cashbackHelp}</small>
                    </span>
                  </label>
                  {cashbackOn && (
                    <div className="cashback-box">
                      <div className="row2">
                        <Field label={ui.form.cashbackPct} htmlFor="tp-cbpct" error={fieldErr('cashback_bp') ?? local.cashbackPct}>
                          <span className="pct-input">
                            <input id="tp-cbpct" className="input num" inputMode="decimal" value={cashbackPct} onChange={(e) => setCashbackPct(e.target.value)}
                              placeholder="1,0" />
                            <span className="muted">%</span>
                          </span>
                        </Field>
                        <Field label={ui.form.cashbackTo} htmlFor="tp-cbto" error={fieldErr('cashback_account_id') ?? local.cashbackTo}>
                          <AccountSelect id="tp-cbto" value={cashbackTo} onChange={setCashbackTo} accounts={accounts} all={allAccounts} />
                        </Field>
                      </div>
                      <Field label={ui.form.cashbackDate} htmlFor="tp-cbdate" error={fieldErr('cashback_date') ?? local.cashbackDate}>
                        <span className="cashback-date">
                          <DateField id="tp-cbdate" value={cashbackDate} min={date || undefined} onChange={setCashbackDate} />
                          {cashbackDate && (
                            <button type="button" className="icon-btn" aria-label={ui.form.cashbackDateClear} onClick={() => setCashbackDate('')}>
                              <X />
                            </button>
                          )}
                        </span>
                        <small className="muted field-help">{ui.form.cashbackDateHelp}</small>
                      </Field>
                      {cashbackDue !== null && cashbackDue > 0 && cashbackDest && (cashbackDate || date) && (
                        <p className="cashback-result">
                          {ui.form.cashback} <span className="num up">{formatCents(cashbackDue, { sign: true, currency: true })}</span> {ui.form.cashbackOnDay(cashbackDest.name, formatDayMonth(cashbackDate || date))}
                          {cashbackDest.kind === 'investment' && <span className="tag capital">{ui.tx.capitalIn}</span>}
                        </p>
                      )}
                    </div>
                  )}
                </>
              )}
              {canOwe && (
                <>
                  <label className="toggle-row">
                    <input type="checkbox" role="switch" className="switch" checked={owing} onChange={(e) => setOwing(e.target.checked)} />
                    <span>
                      <b>{ui.owed.toggle}</b>
                      <small className="muted">{ui.owed.toggleHelp}</small>
                    </span>
                  </label>
                  {(owing || closedShares.length > 0) && (
                    <OwedBox
                      total={Math.abs(cents ?? 0)}
                      rows={owing ? owedDrafts : []}
                      onChange={setOwedDrafts}
                      closed={closedShares}
                      people={owedList?.people ?? []}
                      bad={owedBad}
                      error={local.owed ?? fieldErr('owed')}
                    />
                  )}
                </>
              )}
              </>
            )}
            {linkable.length > 0 && !isDraft && (
              <div className="owed-ask">
                <b>{ui.owed.question}</b>
                {linkable.slice(0, 4).map((i) => (
                  <button type="button" key={i.id} className="owed-pick" aria-pressed={linkShare === i.id} onClick={() => setLinkShare(linkShare === i.id ? '' : i.id)}>
                    <PersonDot name={i.person} />
                    <span className="owed-pick-t">
                      <b>{i.person}</b> · {movementName(i.expense, formatDayMonth(i.expense.date))}
                    </span>
                    <b className="num">{formatCents(i.amount)}</b>
                  </button>
                ))}
                <small className="muted">{ui.owed.questionHelp}</small>
              </div>
            )}
            {cashAccount && !isCost && (events.length > 0 || event) && (
              <Field label={ui.events.field} htmlFor="tp-event" error={fieldErr('event_id')}>
                <select id="tp-event" className="input" value={event} onChange={(e) => setEvent(e.target.value)}>
                  <option value="">{ui.events.noEvent}</option>
                  {events
                    .filter((e) => !e.archived || e.id === event)
                    .map((e) => (
                      <option key={e.id} value={e.id}>
                        {e.name}
                      </option>
                    ))}
                </select>
              </Field>
            )}
            <Field label={ui.form.description} htmlFor="tp-desc" error={fieldErr('description')}>
              <input id="tp-desc" className="input" value={description} onChange={(e) => setDescription(e.target.value)} />
            </Field>
            <Field label={ui.form.note} htmlFor="tp-note" error={fieldErr('note')}>
              <textarea id="tp-note" className="input" rows={2} value={note} onChange={(e) => setNote(e.target.value)} placeholder={ui.form.optional} />
            </Field>
          </>
        )}
      </Panel>
    </form>
  )
}
