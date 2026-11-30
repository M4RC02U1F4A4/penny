import { useEffect, useState, type CSSProperties, type FormEvent, type ReactNode } from 'react'
import { ArrowDown, ArrowLeftRight, Minus, Plus, Trash2 } from 'lucide-react'
import { ApiError } from '../api/client'
import { useAccounts, useCategories, useMerchants, useWrite, writes } from '../api/queries'
import type { Account, Category, Transaction } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { MerchantInput } from '../components/MerchantInput'
import { Panel } from '../components/Shell'
import { fieldText, formErrorText, it } from '../i18n/it'
import { today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'

type Kind = 'expense' | 'income' | 'transfer'

export interface Preset {
  kind?: Kind
  account?: string
  to?: string
}

function amountText(cents: number): string {
  return formatCents(Math.abs(cents))
}

/** The active accounts; with all (archived included), also the archived one
 * already chosen, so editing on an archived account keeps it. */
export function AccountSelect({ id, value, onChange, accounts, all, exclude }: {
  id: string
  value: string
  onChange: (v: string) => void
  accounts: Account[]
  all?: Account[]
  exclude?: string
}) {
  const kept = accounts.some((a) => a.id === value) ? undefined : all?.find((a) => a.id === value)
  return (
    <select id={id} className="input" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="" disabled>
        —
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

/** Categories grouped under their parents; the system ones (assigned by the
 * server only) are left out, except Spese di gestione with withFees: on a
 * movement of a cash account it makes the movement the management cost of
 * an investment, and the server keeps that category. */
export function CategorySelect({ id, value, onChange, categories, withFees }: {
  id: string
  value: string
  onChange: (v: string) => void
  categories: Category[]
  withFees?: boolean
}) {
  const pickable = categories.filter((c) => !c.system_key)
  const tops = pickable.filter((c) => !c.parent_id)
  const fees = withFees ? categories.find((c) => c.system_key === 'investment_fees') : undefined
  const feesParent = categories.find((c) => c.id === fees?.parent_id)
  return (
    <select id={id} className="input" value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="">{it.form.noCategory}</option>
      {fees && (
        <optgroup label={feesParent?.name ?? fees.name}>
          <option value={fees.id}>{fees.name}</option>
        </optgroup>
      )}
      {tops.map((p) => {
        const kids = pickable.filter((c) => c.parent_id === p.id)
        if (kids.length === 0)
          return (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          )
        return (
          <optgroup key={p.id} label={p.name}>
            <option value={p.id}>{p.name}</option>
            {kids.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </optgroup>
        )
      })}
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

export function TransactionPanel({ tx, preset, onClose }: { tx: Transaction | null; preset?: Preset; onClose: () => void }) {
  const accounts = useAccounts().data ?? []
  const allAccounts = useAccounts(true).data ?? accounts
  const categories = useCategories().data ?? []
  const merchants = useMerchants().data ?? []
  const tr = tx?.transfer ?? null
  const editing = tx !== null
  const initialKind: Kind = tr ? 'transfer' : tx ? (tx.amount < 0 ? 'expense' : 'income') : preset?.kind ?? 'expense'

  const [kind, setKind] = useState<Kind>(initialKind)
  const [account, setAccount] = useState(tr?.from_account_id ?? tx?.account_id ?? preset?.account ?? '')
  const [to, setTo] = useState(tr?.to_account_id ?? preset?.to ?? '')
  const [amount, setAmount] = useState(tr ? amountText(tr.amount) : tx ? amountText(tx.amount) : '')
  const [date, setDate] = useState(tr?.date ?? tx?.date ?? today())
  const [description, setDescription] = useState(tx && !tr ? tx.description : '')
  const [category, setCategory] = useState(tx?.category_id ?? '')
  const [merchant, setMerchant] = useState(tx?.merchant_name ?? '')
  const [note, setNote] = useState(tr?.note ?? tx?.note ?? '')
  const [capital, setCapital] = useState(tx?.capital_flow ?? false)
  const [feeCost, setFeeCost] = useState(tx?.fee_cost_account_id ?? '')
  const [fee, setFee] = useState(tr && tr.fee > 0 ? amountText(tr.fee) : '')
  const [payer, setPayer] = useState<'from' | 'to'>(tr && tr.fee_account_id === tr.to_account_id ? 'to' : 'from')
  const [costOf, setCostOf] = useState<'from' | 'to'>(tr && tr.fee_cost_account_id === tr.from_account_id ? 'from' : 'to')
  const [error, setError] = useState<ApiError | null>(null)
  const [local, setLocal] = useState<Record<string, string>>({})
  // A new movement starts on the first account once the list arrives.
  useEffect(() => {
    if (!account && accounts[0]) setAccount(accounts[0].id)
  }, [account, accounts])

  const save = useWrite(async () => {
    const cents = parseEuro(amount)
    const feeCents = fee.trim() === '' ? 0 : parseEuro(fee)
    const bad: Record<string, string> = {}
    if (cents === null || cents === 0) bad.amount = fieldText('invalid')
    if (feeCents === null || (feeCents ?? 0) < 0) bad.fee = fieldText('invalid')
    if (!account) bad.account = fieldText('required')
    if (kind === 'transfer' && !to) bad.to = fieldText('required')
    const feesCat = categories.find((c) => c.system_key === 'investment_fees')
    if (kind !== 'transfer' && feesCat && category === feesCat.id && !feeCost) bad.feeCost = fieldText('required')
    if (!date) bad.date = fieldText('required')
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
    const invest = allAccounts.find((a) => a.id === account)?.kind === 'investment'
    const fees = categories.find((c) => c.system_key === 'investment_fees')
    const isCost = !invest && !!fees && category === fees.id
    const body = {
      account_id: account,
      date,
      amount: kind === 'expense' ? -abs : abs,
      description,
      category_id: category || null,
      note,
      needs_review: false,
      capital_flow: invest && capital,
      fee_cost_account_id: isCost ? feeCost || null : null,
      ...(merchant.trim() ? { merchant: merchant.trim() } : { merchant_id: null }),
    }
    return tx ? writes.updateTransaction({ id: tx.id, ...body }) : writes.createTransaction(body)
  })
  const remove = useWrite(async () => (tr ? writes.deleteTransfer(tr.id) : writes.deleteTransaction(tx!.id)))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    save.mutate(undefined, {
      onSuccess: onClose,
      onError: (err) => setError(err instanceof ApiError ? err : new ApiError(0, 'fallback', '')),
    })
  }
  const fieldErr = (name: string) => local[name] ?? (error?.fieldCode(name) ? fieldText(error.fieldCode(name)) : undefined)

  const fromAcc = allAccounts.find((a) => a.id === account)
  const toAcc = allAccounts.find((a) => a.id === to)
  const bothInvest = fromAcc?.kind === 'investment' && toAcc?.kind === 'investment'
  const cat = categories.find((c) => c.id === category)
  const cashAccount = fromAcc?.kind === 'cash'
  const isCost = cashAccount && cat?.system_key === 'investment_fees'
  const investments = accounts.filter((a) => a.kind === 'investment')
  // The fields with a place for their error on this form.
  const slots =
    kind === 'transfer'
      ? ['from_account_id', 'to_account_id', 'amount', 'date', 'fee', 'fee_account_id', 'note', ...(bothInvest ? ['fee_cost_account_id'] : [])]
      : ['amount', 'account_id', 'date', 'capital_flow', 'merchant', 'category_id', 'fee_cost_account_id', 'description', 'note']
  const general = formErrorText(error, slots)

  const title = kind === 'transfer' && tr ? it.form.transfer : editing ? it.form.editTransaction : it.form.newTransaction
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
    <form className="panel-form" onSubmit={submit} noValidate>
      <Panel
        title={title}
        icon={icon}
        onClose={onClose}
        footer={
          <>
            {editing ? (
              <button
                type="button"
                className="btn danger"
                onClick={() => {
                  if (window.confirm(it.form.confirmDelete)) remove.mutate(undefined, { onSuccess: onClose })
                }}
              >
                <Trash2 />
                {it.actions.delete}
              </button>
            ) : (
              <span className="panel-hint">{kind === 'expense' ? it.form.hintExpense : kind === 'income' ? it.form.hintIncome : ''}</span>
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {editing ? it.actions.saveChanges : kind === 'transfer' ? it.actions.save : it.form.saveTransaction}
            </button>
          </>
        }
      >
        {!tr && (
          <div className="seg wide" role="group">
            {(['expense', 'income', 'transfer'] as Kind[])
              .filter((k) => !editing || k !== 'transfer')
              .map((k) => (
                <button type="button" key={k} aria-pressed={k === kind} onClick={() => setKind(k)}>
                  {k === 'expense' ? <Minus /> : k === 'income' ? <Plus /> : <ArrowLeftRight />}
                  {k === 'expense' ? it.form.expense : k === 'income' ? it.form.income : it.form.transfer}
                </button>
              ))}
          </div>
        )}
        {general && <div className="form-error">{general}</div>}

        {kind === 'transfer' ? (
          <>
            <Field label={it.form.from} htmlFor="tp-from" error={fieldErr('from_account_id') ?? local.account}>
              <AccountSelect id="tp-from" value={account} onChange={setAccount} accounts={accounts} all={allAccounts} exclude={to} />
            </Field>
            <div className="swap" aria-hidden>
              <ArrowDown />
            </div>
            <Field label={it.form.to} htmlFor="tp-to" error={fieldErr('to_account_id') ?? local.to}>
              <AccountSelect id="tp-to" value={to} onChange={setTo} accounts={accounts} all={allAccounts} exclude={account} />
            </Field>
            <div className="row2">
              <Field label={it.form.amount} htmlFor="tp-amount" error={fieldErr('amount')}>
                <input id="tp-amount" className="input num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} placeholder="0,00" />
              </Field>
              <Field label={it.form.date} htmlFor="tp-date" error={fieldErr('date')}>
                <input id="tp-date" type="date" className="input" value={date} onChange={(e) => setDate(e.target.value)} required />
              </Field>
            </div>
            <div className="row2">
              <Field label={it.form.fee} htmlFor="tp-fee" error={fieldErr('fee')}>
                <input id="tp-fee" className="input num" inputMode="decimal" value={fee} onChange={(e) => setFee(e.target.value)} placeholder="0,00" />
              </Field>
              <Field label={it.form.paidBy} htmlFor="tp-payer" error={fieldErr('fee_account_id')}>
                <select id="tp-payer" className="input" value={payer} onChange={(e) => setPayer(e.target.value as 'from' | 'to')}>
                  <option value="from">{fromAcc?.name ?? it.form.from}</option>
                  <option value="to">{toAcc?.name ?? it.form.to}</option>
                </select>
              </Field>
            </div>
            {bothInvest && (
              <Field label={it.form.feeCostOf} htmlFor="tp-cost" error={fieldErr('fee_cost_account_id')}>
                <select id="tp-cost" className="input" value={costOf} onChange={(e) => setCostOf(e.target.value as 'from' | 'to')}>
                  <option value="to">{toAcc?.name}</option>
                  <option value="from">{fromAcc?.name}</option>
                </select>
              </Field>
            )}
            <Field label={it.form.note} htmlFor="tp-note" error={fieldErr('note')}>
              <input id="tp-note" className="input" value={note} onChange={(e) => setNote(e.target.value)} />
            </Field>
            <div className="note-box">{it.form.transferHelp}</div>
          </>
        ) : (
          <>
            <Field label={it.form.amount} htmlFor="tp-amount" error={fieldErr('amount')}>
              <input id="tp-amount" className="input num big-amount" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)}
                placeholder="0,00 €" autoFocus={!editing} />
            </Field>
            <div className="row2">
              <Field label={it.form.account} htmlFor="tp-account" error={fieldErr('account_id') ?? local.account}>
                <AccountSelect id="tp-account" value={account} onChange={setAccount} accounts={accounts} all={allAccounts} />
              </Field>
              <Field label={it.form.date} htmlFor="tp-date" error={fieldErr('date')}>
                <input id="tp-date" type="date" className="input" value={date} onChange={(e) => setDate(e.target.value)} required />
              </Field>
            </div>
            {fromAcc?.kind === 'investment' && (
              <label className="toggle-row capital-row">
                <input type="checkbox" role="switch" className="switch" checked={capital} onChange={(e) => setCapital(e.target.checked)} />
                <span>
                  <b>{kind === 'expense' ? it.form.capitalOut : it.form.capitalIn}</b>
                  <small className="muted">{kind === 'expense' ? it.form.capitalOutHelp : it.form.capitalInHelp}</small>
                  {fieldErr('capital_flow') && <span className="field-error">{fieldErr('capital_flow')}</span>}
                </span>
              </label>
            )}
            <Field label={it.form.merchant} htmlFor="tp-merchant" error={fieldErr('merchant')}>
              <MerchantInput id="tp-merchant" value={merchant} onChange={setMerchant} merchants={merchants} />
            </Field>
            <Field label={it.form.category} htmlFor="tp-cat" error={fieldErr('category_id')}>
              <CategorySelect
                id="tp-cat"
                value={category}
                onChange={(v) => {
                  setCategory(v)
                  if (!feeCost && investments[0]) setFeeCost(investments[0].id)
                }}
                categories={categories}
                withFees={cashAccount}
              />
            </Field>
            {isCost && (
              <Field label={it.form.costOf} htmlFor="tp-costof" error={fieldErr('fee_cost_account_id') ?? local.feeCost}>
                <AccountSelect id="tp-costof" value={feeCost} onChange={setFeeCost} accounts={investments} all={allAccounts} />
                <small className="muted field-help">{it.form.costOfHelp}</small>
              </Field>
            )}
            <Field label={it.form.description} htmlFor="tp-desc" error={fieldErr('description')}>
              <input id="tp-desc" className="input" value={description} onChange={(e) => setDescription(e.target.value)} />
            </Field>
            <Field label={it.form.note} htmlFor="tp-note" error={fieldErr('note')}>
              <textarea id="tp-note" className="input" rows={2} value={note} onChange={(e) => setNote(e.target.value)} placeholder={it.form.optional} />
            </Field>
          </>
        )}
      </Panel>
    </form>
  )
}
