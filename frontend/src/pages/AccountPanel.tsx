import { useState, type FormEvent } from 'react'
import { ApiError } from '../api/client'
import { useWrite, writes } from '../api/queries'
import { ACCOUNT_ICONS, COLORS } from '../components/Icon'
import { Panel } from '../components/Shell'
import { errorText, fieldText, it } from '../i18n/it'
import { today } from '../lib/dates'
import { parseEuro } from '../lib/money'

const SUBTYPES: Record<'cash' | 'investment', string[]> = {
  cash: ['current', 'credit_card', 'cash', 'savings'],
  investment: ['brokerage', 'pension', 'deposit', 'other'],
}

const LOOK: Record<string, [string, string]> = {
  current: ['#1570ef', 'landmark'],
  credit_card: ['#7839ee', 'credit-card'],
  cash: ['#10a861', 'banknote'],
  savings: ['#0d9488', 'piggy-bank'],
  brokerage: ['#d97706', 'trending-up'],
  pension: ['#0d9488', 'trending-up'],
  deposit: ['#db5a54', 'vault'],
  other: ['#64748b', 'coins'],
}

export function AccountPanel({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState('')
  const [kind, setKind] = useState<'cash' | 'investment'>('cash')
  const [subtype, setSubtype] = useState('current')
  const [opening, setOpening] = useState(today())
  const [balance, setBalance] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  const create = useWrite(writes.createAccount)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = balance.trim() === '' ? 0 : parseEuro(balance)
    if (cents === null) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'opening_balance', code: 'invalid' }]))
    const [color, icon] = LOOK[subtype] ?? [COLORS[0]!, ACCOUNT_ICONS[0]!]
    create.mutate(
      { name: name.trim(), kind, subtype, opening_date: opening, opening_balance: cents, color, icon },
      { onSuccess: onClose, onError: (x) => setError(x instanceof ApiError ? x : new ApiError(0, 'fallback', '')) },
    )
  }
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  return (
    <form className="panel-form" onSubmit={submit}>
      <Panel
        title={it.account.newTitle}
        onClose={onClose}
        footer={
          <>
            <span />
            <button type="submit" className="btn dark" disabled={create.isPending}>
              {it.actions.save}
            </button>
          </>
        }
      >
        {error && error.code !== 'validation_failed' && <div className="form-error">{errorText(error.code)}</div>}
        <div className="field">
          <label htmlFor="a-name">{it.account.name}</label>
          <input id="a-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus />
          {err('name') && <span className="field-error">{err('name')}</span>}
        </div>
        <div className="seg wide" role="group" aria-label={it.account.kind}>
          {(['cash', 'investment'] as const).map((k) => (
            <button type="button" key={k} aria-pressed={k === kind} onClick={() => { setKind(k); setSubtype(SUBTYPES[k][0]!) }}>
              {it.account.kinds[k]}
            </button>
          ))}
        </div>
        <div className="field">
          <label htmlFor="a-sub">{it.account.subtype}</label>
          <select id="a-sub" className="input" value={subtype} onChange={(e) => setSubtype(e.target.value)}>
            {SUBTYPES[kind].map((s) => (
              <option key={s} value={s}>
                {it.account.subtypes[s]}
              </option>
            ))}
          </select>
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="a-open">{it.account.openingDate}</label>
            <input id="a-open" type="date" className="input" value={opening} onChange={(e) => setOpening(e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="a-bal">{it.account.openingBalance}</label>
            <input id="a-bal" className="input num" inputMode="decimal" placeholder="0,00" value={balance} onChange={(e) => setBalance(e.target.value)} />
            {err('opening_balance') && <span className="field-error">{err('opening_balance')}</span>}
          </div>
        </div>
      </Panel>
    </form>
  )
}
