import { useState, type CSSProperties, type FormEvent } from 'react'
import { Scale } from 'lucide-react'
import { useAccounts, useCapitalFlows, useValuations, useWrite, writes } from '../api/queries'
import type { Account } from '../api/types'
import { Icon } from '../components/Icon'
import { Modal } from '../components/Modal'
import { errorText, ui } from '../i18n'
import { addDays, formatDayMonth, today } from '../lib/dates'
import { formatCents, formatMaybe, parseEuro } from '../lib/money'
import { DateField } from '../components/DateField'

/** "Aggiorna valore" (frame 14): the value of an investment at the end of a
 * day, with what changed since the last valuation. */
export function ValuationDialog({ account, onClose }: { account?: Account; onClose: () => void }) {
  const open = (useAccounts().data ?? []).filter((a) => a.kind === 'investment')
  // An archived one is there when the dialog is about it (issue #259).
  const investments = account && !open.some((a) => a.id === account.id) ? [account, ...open] : open
  const [accountId, setAccountId] = useState(account?.id ?? investments[0]?.id ?? '')
  const current = investments.find((a) => a.id === accountId) ?? account
  const [date, setDate] = useState(today())
  // The comparison is with the last valuation before the chosen date, and
  // the money moved in or out between the two (newest valuation first):
  // transfer legs and capital flows.
  const last = useValuations(accountId || undefined).data?.find((v) => v.date < date)
  const after = useCapitalFlows(accountId, last ? addDays(last.date, 1) : undefined, date, !!last && !!date)
  const flows = after?.reduce((s, t) => s + t.amount, 0) ?? null
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const save = useWrite(writes.createValuation)
  const cents = parseEuro(value)
  const gain = last && cents !== null && flows !== null ? cents - last.value - flows : null
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (cents === null) return setError(ui.fields.invalid!)
    save.mutate({ account: accountId, date, value: cents }, { onSuccess: onClose, onError: (x) => setError(errorText(x)) })
  }
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={ui.account.valueTitle}
        icon={<Scale />}
        onClose={onClose}
        footer={
          <>
            <span className="note">{ui.account.oneByDate}</span>
            <button type="button" className="btn" onClick={onClose}>
              {ui.actions.cancel}
            </button>
            <button type="submit" className="btn dark" disabled={save.isPending || !accountId}>
              {ui.account.saveValue}
            </button>
          </>
        }
      >
        {error && <div className="form-error">{error}</div>}
        <div className="field">
          <label htmlFor="v-acc">{ui.form.account}</label>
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
            <label htmlFor="v-date">{ui.form.date}</label>
            <DateField id="v-date" value={date} onChange={setDate} />
          </div>
          <div className="field">
            <label htmlFor="v-value">{ui.account.valueOfAccount}</label>
            <input id="v-value" className="input num" inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} placeholder="0,00 €" autoFocus />
          </div>
        </div>
        {last && (
          <div className="info-rows">
            <div>
              <span>{ui.account.lastValuation(formatDayMonth(last.date))}</span>
              <b className="num">{formatCents(last.value, { currency: true })}</b>
            </div>
            <div>
              <span>{ui.account.flowsAfter}</span>
              <b className="num">{formatMaybe(flows, { currency: true })}</b>
            </div>
            {gain !== null && (
              <div>
                <span>{ui.account.gainSince}</span>
                <b className={`num ${gain >= 0 ? 'up' : 'down'}`}>{formatCents(gain, { sign: true, currency: true })}</b>
              </div>
            )}
          </div>
        )}
      </Modal>
    </form>
  )
}
