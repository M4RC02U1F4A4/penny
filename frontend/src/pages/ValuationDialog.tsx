import { useState, type CSSProperties, type FormEvent } from 'react'
import { Scale } from 'lucide-react'
import { ApiError } from '../api/client'
import { useAccounts, useTransactions, useValuations, useWrite, writes } from '../api/queries'
import type { Account } from '../api/types'
import { Icon } from '../components/Icon'
import { Modal } from '../components/Modal'
import { errorText, it } from '../i18n/it'
import { addDays, formatDayMonth, today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'

/** "Aggiorna valore" (frame 14): the value of an investment at the end of a
 * day, with what changed since the last valuation. */
export function ValuationDialog({ account, onClose }: { account?: Account; onClose: () => void }) {
  const investments = (useAccounts().data ?? []).filter((a) => a.kind === 'investment')
  const [accountId, setAccountId] = useState(account?.id ?? investments[0]?.id ?? '')
  const current = investments.find((a) => a.id === accountId) ?? account
  const [date, setDate] = useState(today())
  // The comparison is with the last valuation before the chosen date, and
  // the money moved in or out between the two (newest valuation first):
  // transfer legs and capital flows.
  const last = useValuations(accountId || undefined).data?.find((v) => v.date < date)
  const after = useTransactions({ account: accountId, from: last ? addDays(last.date, 1) : undefined, to: date }, 200, !!last && !!date)
  const flows = last
    ? (after.data?.pages.flatMap((p) => p.items) ?? []).filter((t) => t.transfer_id !== null || t.capital_flow).reduce((s, t) => s + t.amount, 0)
    : 0
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const save = useWrite(writes.createValuation)
  const cents = parseEuro(value)
  const gain = last && cents !== null ? cents - last.value - flows : null
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (cents === null) return setError(it.fields.invalid!)
    save.mutate({ account: accountId, date, value: cents }, { onSuccess: onClose, onError: (x) => setError(errorText(x instanceof ApiError ? x.code : undefined)) })
  }
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={it.account.valueTitle}
        icon={<Scale />}
        onClose={onClose}
        footer={
          <>
            <span className="note">{it.account.oneByDate}</span>
            <button type="button" className="btn" onClick={onClose}>
              {it.actions.cancel}
            </button>
            <button type="submit" className="btn dark" disabled={save.isPending || !accountId}>
              {it.account.saveValue}
            </button>
          </>
        }
      >
        {error && <div className="form-error">{error}</div>}
        <div className="field">
          <label htmlFor="v-acc">{it.form.account}</label>
          <div className="with-icon-select">
            {current && (
              <span className="ic sq" style={{ '--c': current.color } as CSSProperties}>
                <Icon name={current.icon} />
              </span>
            )}
            <select id="v-acc" className="input" value={accountId} onChange={(e) => setAccountId(e.target.value)}>
              {investments.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </div>
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="v-date">{it.form.date}</label>
            <input id="v-date" type="date" className="input" value={date} onChange={(e) => setDate(e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="v-value">{it.account.valueOfAccount}</label>
            <input id="v-value" className="input num" inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} placeholder="0,00 €" autoFocus />
          </div>
        </div>
        {last && (
          <div className="info-rows">
            <div>
              <span>{it.account.lastValuation(formatDayMonth(last.date))}</span>
              <b className="num">{formatCents(last.value, { currency: true })}</b>
            </div>
            <div>
              <span>{it.account.flowsAfter}</span>
              <b className="num">{formatCents(flows, { currency: true })}</b>
            </div>
            {gain !== null && (
              <div>
                <span>{it.account.gainSince}</span>
                <b className={`num ${gain >= 0 ? 'up' : 'down'}`}>{formatCents(gain, { sign: true, currency: true })}</b>
              </div>
            )}
          </div>
        )}
      </Modal>
    </form>
  )
}
