// Da ricevere (issue #200, canvas frame 69): the shares others still owe
// back, by person; «Ricevuto» turns them into refunds.
import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { ChevronLeft, ChevronRight, Ellipsis } from 'lucide-react'
import { ApiError } from '../../api/client'
import { useAccounts, useCategories, useOwed, useTransactions, useWrite, writes } from '../../api/queries'
import type { OwedItem } from '../../api/types'
import { useConfirm } from '../../components/Confirm'
import { LoadError } from '../../components/LoadError'
import { Modal } from '../../components/Modal'
import { fieldText, formErrorText, ui } from '../../i18n'
import { formatDayMonth, today as todayDate } from '../../lib/dates'
import { formatCents, parseEuro } from '../../lib/money'
import { LATE_DAYS, byPerson, waitingDays } from '../../lib/owed'
import { usePopover } from '../../lib/usePopover'
import { Page } from '../panels'
import { AccountSelect } from '../TransactionPanel'
import { PersonDot } from './OwedBox'
import '../../styles/owed.css'
import { DateField } from '../../components/DateField'

const total = (items: OwedItem[]) => items.reduce((n, i) => n + i.amount, 0)
const what = (i: OwedItem) => i.expense.merchant_name || i.expense.description || formatDayMonth(i.expense.date)

/** The overview's card: the total still owed and by whom, only when
 * something is. */
export function OwedCard({ items }: { items: OwedItem[] }) {
  if (items.length === 0) return null
  const people = byPerson(items)
  return (
    <Link to="/da-ricevere" className="card owed-card">
      <div className="card-hd">
        <h2>{ui.owed.title}</h2>
        <span className="link">
          {ui.owed.see} <ChevronRight />
        </span>
      </div>
      <div className="owed-big num">{formatCents(total(items), { currency: true })}</div>
      <div className="owed-who">
        <span className="owed-dots">
          {people.slice(0, 4).map((p) => (
            <PersonDot key={p.person} name={p.person} small />
          ))}
        </span>
        <span>{ui.owed.from(people.map((p) => p.person))}</span>
      </div>
    </Link>
  )
}

export function OverviewOwedCard() {
  return <OwedCard items={useOwed().data?.items ?? []} />
}

/** A person's ••• menu: part of one share received, or let it go. */
function PersonMenu({ person, items, onPartly }: { person: string; items: OwedItem[]; onPartly: () => void }) {
  const { open, setOpen, ref } = usePopover()
  const ask = useConfirm()
  // One share after the other: the first failure stops the rest and is
  // shown, and the list reloads with what was let go (issue #219).
  const forgive = useWrite(async (ids: string[]) => {
    for (const id of ids) await writes.forgiveOwed(id)
  })
  const letGo = async () => {
    setOpen(false)
    if (await ask({ title: ui.owed.forgiveTitle(person, formatCents(total(items), { currency: true })), body: ui.owed.forgiveBody, action: ui.owed.forgive, icon: 'archive' }))
      forgive.mutate(items.map((i) => i.id))
  }
  return (
    <div className="owed-menu" ref={ref}>
      <button type="button" className="icon-btn" aria-label={ui.owed.more} aria-expanded={open} onClick={() => setOpen(!open)}>
        <Ellipsis />
      </button>
      {open && (
        <div className="owed-menu-pop" role="menu">
          <button type="button" role="menuitem" onClick={() => (setOpen(false), onPartly())}>
            {ui.owed.partly}
          </button>
          <button type="button" role="menuitem" onClick={letGo}>
            {ui.owed.forgive} <span className="muted">· {ui.owed.forgiveHelp}</span>
          </button>
        </div>
      )}
    </div>
  )
}

/** The open shares by person, each with its expenses and «Ricevuto». */
export function OwedList({ items, today, onReceive }: { items: OwedItem[]; today: string; onReceive: (person: string, ids: string[], partly: boolean) => void }) {
  return (
    <>
      {byPerson(items).map((p) => (
        <div key={p.person} className="card owed-person">
          <div className="owed-hd">
            <PersonDot name={p.person} />
            <b className="owed-name">{p.person}</b>
            <b className="num">{formatCents(p.total)}</b>
            <PersonMenu person={p.person} items={p.items} onPartly={() => onReceive(p.person, p.items.map((i) => i.id), true)} />
          </div>
          {p.items.map((i) => {
            const days = waitingDays(i.expense.date, today)
            return (
              <div key={i.id} className="owed-line">
                <span>
                  {what(i)} · {formatDayMonth(i.expense.date)}
                  {days > LATE_DAYS && (
                    <>
                      {' · '}
                      <span className="late">{ui.owed.waiting(days)}</span>
                    </>
                  )}
                </span>
                <span className="num">{formatCents(i.amount)}</span>
              </div>
            )
          })}
          <div className="owed-go">
            <button type="button" className="btn dark" onClick={() => onReceive(p.person, p.items.map((i) => i.id), false)}>
              {ui.owed.receive}
            </button>
          </div>
        </div>
      ))}
    </>
  )
}

/** «Ricevuto»: on which account and day the money came; with one share,
 * also how much of it (partly), or the income already recorded. */
function ReceiveDialog({ person, shares, partly, onClose }: { person: string; shares: OwedItem[]; partly: boolean; onClose: () => void }) {
  const accounts = (useAccounts().data ?? []).filter((a) => a.kind === 'cash')
  const categories = useCategories().data ?? []
  const [chosen, setChosen] = useState(shares[0]?.id ?? '')
  const one = partly ? shares.filter((s) => s.id === chosen) : shares
  const first = one[0]
  const [account, setAccount] = useState(() => (accounts.some((a) => a.id === first?.expense.account_id) ? first!.expense.account_id! : ''))
  const [date, setDate] = useState(todayDate())
  const [amount, setAmount] = useState('')
  const [picking, setPicking] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const [local, setLocal] = useState<Record<string, string>>({})
  const acc = account || accounts[0]?.id || ''
  const sum = total(one)
  const incomes = useTransactions(
    { kind: 'income', amount_min: first?.amount, amount_max: first?.amount, from: first?.expense.date, to: todayDate() },
    20,
    picking && one.length === 1,
  ).data?.pages.flatMap((p) => p.items).filter((t) => !t.draft && !t.transfer_id && accounts.some((a) => a.id === t.account_id)) ?? []
  const receive = useWrite(async () => {
    const cents = partly ? parseEuro(amount) : null
    if (partly && (cents === null || cents <= 0 || cents > sum)) {
      setLocal({ amount: fieldText(cents !== null && cents > sum ? 'owed_amount_too_large' : 'invalid') })
      throw new ApiError(422, 'validation_failed', '')
    }
    setLocal({})
    return writes.receiveOwed({ ids: one.map((s) => s.id), account_id: acc, date, ...(cents !== null ? { amount: cents } : {}) })
  })
  const link = useWrite((txID: string) => writes.linkOwed({ id: first!.id, transaction_id: txID }))
  const onError = (err: Error) => setError(err instanceof ApiError ? err : new ApiError(0, 'fallback', ''))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    receive.mutate(undefined, { onSuccess: onClose, onError })
  }
  const general = formErrorText(error, ['account_id', 'date', 'amount'])
  const catName = (id: string | null) => categories.find((c) => c.id === id)?.name ?? ui.tx.uncategorised
  const shown = partly ? parseEuro(amount) ?? 0 : sum
  if (picking && first)
    return (
      <Modal title={ui.owed.pickTitle} onClose={onClose} icon={<button type="button" className="icon-btn" aria-label={ui.actions.back} onClick={() => setPicking(false)}><ChevronLeft /></button>}>
        <p className="muted owed-help">{ui.owed.pickHelp}</p>
        {general && <div className="form-error">{general}</div>}
        {incomes.length === 0 && <div className="empty">{ui.owed.noneToPick}</div>}
        {incomes.map((t) => (
          <button key={t.id} type="button" className="owed-income" onClick={() => link.mutate(t.id, { onSuccess: onClose, onError })}>
            <span>
              <b>{t.merchant_name || t.description || ui.tx.uncategorised}</b>
              <small className="muted">{formatDayMonth(t.date)} · {accounts.find((a) => a.id === t.account_id)?.name}</small>
            </span>
            <b className="num up">{formatCents(t.amount, { sign: true })}</b>
          </button>
        ))}
      </Modal>
    )
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={ui.owed.gave(person, formatCents(shown, { currency: true }))}
        onClose={onClose}
        footer={
          <button type="submit" className="btn dark" disabled={receive.isPending || !acc}>
            {ui.owed.mark}
          </button>
        }
      >
        {general && <div className="form-error">{general}</div>}
        {partly && shares.length > 1 && (
          <div className="field">
            <label htmlFor="ow-share">{ui.owed.title}</label>
            <select id="ow-share" className="input" value={chosen} onChange={(e) => setChosen(e.target.value)}>
              {shares.map((s) => (
                <option key={s.id} value={s.id}>
                  {what(s)} · {formatDayMonth(s.expense.date)} · {formatCents(s.amount)}
                </option>
              ))}
            </select>
          </div>
        )}
        {partly && (
          <div className="field">
            <label htmlFor="ow-amount">{ui.owed.howMuch}</label>
            <input id="ow-amount" className="input num" inputMode="decimal" placeholder={formatCents(sum)} value={amount} onChange={(e) => setAmount(e.target.value)} />
            {local.amount && <span className="field-error">{local.amount}</span>}
          </div>
        )}
        <div className="field">
          <label htmlFor="ow-account">{ui.owed.intoAccount}</label>
          <AccountSelect id="ow-account" value={acc} onChange={setAccount} accounts={accounts} />
          {error?.fieldCode('account_id') && <span className="field-error">{fieldText(error.fieldCode('account_id'))}</span>}
        </div>
        <div className="field">
          <label htmlFor="ow-date">{ui.form.date}</label>
          <DateField id="ow-date" value={date} onChange={setDate} />
        </div>
        <div className="owed-note">
          {ui.owed.refunds(one.length)}{' '}
          {one.map((s, i) => (
            <span key={s.id}>
              {i > 0 && ', '}
              <b>{ui.owed.refundLine(formatCents(partly ? shown : s.amount), catName(s.expense.category_id))}</b>
            </span>
          ))}
        </div>
        {one.length === 1 && (
          <button type="button" className="owed-link" onClick={() => setPicking(true)}>
            {ui.owed.already} <ChevronRight />
          </button>
        )}
      </Modal>
    </form>
  )
}

export function OwedPage() {
  const q = useOwed()
  const items = q.data?.items ?? []
  const [receiving, setReceiving] = useState<{ person: string; ids: string[]; partly: boolean } | null>(null)
  const people = byPerson(items).length
  const subtitle = items.length > 0 ? ui.owed.summary(formatCents(total(items), { currency: true }), people) : undefined
  return (
    <Page title={ui.owed.title} phone={{ back: '/', subtitle }}>
      {subtitle && <p className="muted owed-sub d-only">{subtitle}</p>}
      {q.isError && <LoadError error={q.error} className="card" />}
      {q.isSuccess && items.length === 0 && <div className="card empty">{ui.owed.none}</div>}
      <div className="owed-list">
        <OwedList items={items} today={todayDate()} onReceive={(person, ids, partly) => setReceiving({ person, ids, partly })} />
      </div>
      {receiving && (
        <ReceiveDialog
          person={receiving.person}
          shares={items.filter((i) => receiving.ids.includes(i.id))}
          partly={receiving.partly}
          onClose={() => setReceiving(null)}
        />
      )}
    </Page>
  )
}
