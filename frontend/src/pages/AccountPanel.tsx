import { useState, type CSSProperties, type FormEvent } from 'react'
import { Trash2 } from 'lucide-react'
import { ApiError, del, toApiError } from '../api/client'
import { useWrite, writes } from '../api/queries'
import type { Account, AccountInput } from '../api/types'
import { useConfirm } from '../components/Confirm'
import { Icon } from '../components/Icon'
import { Modal } from '../components/Modal'
import { fieldText, formErrorText, ui } from '../i18n'
import { today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'
import { DateField } from '../components/DateField'

const SUBTYPES: Record<'cash' | 'investment', string[]> = {
  cash: ['current', 'credit_card', 'cash', 'savings'],
  investment: ['brokerage', 'pension', 'deposit', 'other'],
}

const ICON: Record<string, string> = {
  current: 'landmark', credit_card: 'credit-card', cash: 'banknote', savings: 'piggy-bank',
  brokerage: 'trending-up', pension: 'trending-up', deposit: 'vault', other: 'coins',
}

const ACCOUNT_COLORS = [
  '#1570ef', '#7839ee', '#10a861', '#db2777', '#d97706', '#0d9488', '#db5a54', '#6471eb',
  '#0ea5e9', '#65a30d', '#eab308', '#9333ea', '#e11d48', '#ea580c', '#475569', '#92400e',
]

/** New account, or the edit of one (frame 14, "Nuovo conto"). */
export function AccountDialog({ account, onClose, onDeleted }: { account?: Account; onClose: () => void; onDeleted?: () => void }) {
  const [name, setName] = useState(account?.name ?? '')
  const [kind, setKind] = useState<'cash' | 'investment'>(account?.kind ?? 'cash')
  const [subtype, setSubtype] = useState<string>(account?.subtype ?? 'current')
  const [color, setColor] = useState(account?.color ?? ACCOUNT_COLORS[0]!)
  const [opening, setOpening] = useState(account?.opening_date ?? today())
  const [balance, setBalance] = useState(account && account.opening_balance !== 0 ? formatCents(Math.abs(account.opening_balance)) : '')
  // A choice, not a minus to type: an iPhone's keypad has none (issue #253).
  const [overdrawn, setOverdrawn] = useState((account?.opening_balance ?? 0) < 0)
  const [error, setError] = useState<ApiError | null>(null)
  const save = useWrite((body: AccountInput) => (account ? writes.updateAccount({ id: account.id, ...body }) : writes.createAccount(body)))
  const remove = useWrite(() => del(`/accounts/${account!.id}`), onDeleted ?? onClose)
  const ask = useConfirm()
  const fail = (x: unknown) => setError(toApiError(x))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = balance.trim() === '' ? 0 : parseEuro(balance)
    if (!opening) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'opening_date', code: 'required' }]))
    if (cents === null) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'opening_balance', code: 'invalid' }]))
    const icon = account && account.subtype === subtype ? account.icon : ICON[subtype] ?? 'wallet'
    save.mutate({ name: name.trim(), kind, subtype, opening_date: opening, opening_balance: overdrawn ? -Math.abs(cents) : Math.abs(cents), color, icon }, { onSuccess: onClose, onError: fail })
  }
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  const general = formErrorText(error, ['name', 'opening_date', 'opening_balance'])
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={account ? ui.accountPage.editTitle : ui.account.newTitle}
        onClose={onClose}
        footer={
          <>
            {account && (
              <button type="button" className="btn danger note-left"
                onClick={async () =>
                  (await ask({ title: ui.confirm.account(account.name), body: ui.confirm.accountBody })) &&
                  remove.mutate(undefined, { onError: fail })
                }>
                <Trash2 />
                {ui.actions.delete}
              </button>
            )}
            <button type="button" className="btn" onClick={onClose}>
              {ui.actions.cancel}
            </button>
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {account ? ui.actions.save : ui.account.create}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        <div className="field">
          <label htmlFor="a-name">{ui.account.name}</label>
          <input id="a-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus />
          {err('name') && <span className="field-error">{err('name')}</span>}
        </div>
        <div className="field">
          <span className="label">{ui.account.kind}</span>
          <div className="seg wide" role="group">
            {(['cash', 'investment'] as const).map((k) => (
              <button type="button" key={k} aria-pressed={k === kind} onClick={() => { setKind(k); setSubtype(SUBTYPES[k][0]!) }}>
                {ui.account.kinds[k]}
              </button>
            ))}
          </div>
        </div>
        <div className="field">
          <span className="label">{ui.account.subtypeHelp}</span>
          <div className="tiles">
            {SUBTYPES[kind].map((s) => (
              <button type="button" key={s} className="tile" aria-pressed={s === subtype} onClick={() => setSubtype(s)}>
                <span className="ic sq" style={{ '--c': color } as CSSProperties}>
                  <Icon name={ICON[s]!} />
                </span>
                {ui.account.subtypes[s]}
              </button>
            ))}
          </div>
          <span className="faint small">{kind === 'cash' ? ui.account.investHint : ui.account.cashHint}</span>
        </div>
        <div className="field">
          <span className="label">{ui.account.color}</span>
          <div className="swatches">
            {ACCOUNT_COLORS.map((c) => (
              <button type="button" key={c} className="swatch" style={{ '--c': c } as CSSProperties} aria-pressed={c === color} aria-label={c} onClick={() => setColor(c)} />
            ))}
          </div>
        </div>
        <div className="field">
          <label htmlFor="a-open">{ui.account.openingDate}</label>
          <DateField id="a-open" value={opening} onChange={setOpening} />
          {err('opening_date') && <span className="field-error">{err('opening_date')}</span>}
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="a-bal">{ui.account.openingBalance}</label>
            <input id="a-bal" className="input num" inputMode="decimal" placeholder="0,00" value={balance} onChange={(e) => setBalance(e.target.value)} />
            {err('opening_balance') && <span className="field-error">{err('opening_balance')}</span>}
          </div>
          <div className="field">
            <span className="label" id="a-sign">{ui.account.balanceSign}</span>
            <div className="seg wide as-input" role="group" aria-labelledby="a-sign">
              <button type="button" aria-pressed={!overdrawn} onClick={() => setOverdrawn(false)}>{ui.account.inCredit}</button>
              <button type="button" aria-pressed={overdrawn} onClick={() => setOverdrawn(true)}>{ui.account.overdrawn}</button>
            </div>
          </div>
        </div>
        <span className="faint small">{ui.account.signHint}</span>
        <div className="note-box">{ui.account.openingNote}</div>
      </Modal>
    </form>
  )
}
