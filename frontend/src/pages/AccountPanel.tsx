import { useState, type CSSProperties, type FormEvent } from 'react'
import { Trash2 } from 'lucide-react'
import { ApiError, del } from '../api/client'
import { useWrite, writes } from '../api/queries'
import type { Account, AccountInput } from '../api/types'
import { useConfirm } from '../components/Confirm'
import { Icon } from '../components/Icon'
import { Modal } from '../components/Modal'
import { fieldText, formErrorText, it } from '../i18n/it'
import { today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'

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
  const [balance, setBalance] = useState(account && account.opening_balance !== 0 ? formatCents(account.opening_balance) : '')
  const [error, setError] = useState<ApiError | null>(null)
  const save = useWrite((body: AccountInput) => (account ? writes.updateAccount({ id: account.id, ...body }) : writes.createAccount(body)))
  const remove = useWrite(() => del(`/accounts/${account!.id}`))
  const ask = useConfirm()
  const fail = (x: unknown) => setError(x instanceof ApiError ? x : new ApiError(0, 'fallback', ''))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = balance.trim() === '' ? 0 : parseEuro(balance)
    if (!opening) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'opening_date', code: 'required' }]))
    if (cents === null) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'opening_balance', code: 'invalid' }]))
    const icon = account && account.subtype === subtype ? account.icon : ICON[subtype] ?? 'wallet'
    save.mutate({ name: name.trim(), kind, subtype, opening_date: opening, opening_balance: cents, color, icon }, { onSuccess: onClose, onError: fail })
  }
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  const general = formErrorText(error, ['name', 'opening_date', 'opening_balance'])
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={account ? it.accountPage.editTitle : it.account.newTitle}
        onClose={onClose}
        footer={
          <>
            {account && (
              <button type="button" className="btn danger note-left"
                onClick={async () =>
                  (await ask({ title: it.confirm.account(account.name), body: it.confirm.accountBody })) &&
                  remove.mutate(undefined, { onSuccess: () => (onDeleted ?? onClose)(), onError: fail })
                }>
                <Trash2 />
                {it.actions.delete}
              </button>
            )}
            <button type="button" className="btn" onClick={onClose}>
              {it.actions.cancel}
            </button>
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {account ? it.actions.save : it.account.create}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        <div className="field">
          <label htmlFor="a-name">{it.account.name}</label>
          <input id="a-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus />
          {err('name') && <span className="field-error">{err('name')}</span>}
        </div>
        <div className="field">
          <span className="label">{it.account.kind}</span>
          <div className="seg wide" role="group">
            {(['cash', 'investment'] as const).map((k) => (
              <button type="button" key={k} aria-pressed={k === kind} onClick={() => { setKind(k); setSubtype(SUBTYPES[k][0]!) }}>
                {it.account.kinds[k]}
              </button>
            ))}
          </div>
        </div>
        <div className="field">
          <span className="label">{it.account.subtypeHelp}</span>
          <div className="tiles">
            {SUBTYPES[kind].map((s) => (
              <button type="button" key={s} className="tile" aria-pressed={s === subtype} onClick={() => setSubtype(s)}>
                <span className="ic sq" style={{ '--c': color } as CSSProperties}>
                  <Icon name={ICON[s]!} />
                </span>
                {it.account.subtypes[s]}
              </button>
            ))}
          </div>
          <span className="faint small">{kind === 'cash' ? it.account.investHint : it.account.cashHint}</span>
        </div>
        <div className="field">
          <span className="label">{it.account.color}</span>
          <div className="swatches">
            {ACCOUNT_COLORS.map((c) => (
              <button type="button" key={c} className="swatch" style={{ '--c': c } as CSSProperties} aria-pressed={c === color} aria-label={c} onClick={() => setColor(c)} />
            ))}
          </div>
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="a-open">{it.account.openingDate}</label>
            <input id="a-open" type="date" className="input" value={opening} onChange={(e) => setOpening(e.target.value)} />
            {err('opening_date') && <span className="field-error">{err('opening_date')}</span>}
          </div>
          <div className="field">
            <label htmlFor="a-bal">{it.account.openingBalance}</label>
            <input id="a-bal" className="input num" inputMode="decimal" placeholder="0,00" value={balance} onChange={(e) => setBalance(e.target.value)} />
            {err('opening_balance') && <span className="field-error">{err('opening_balance')}</span>}
          </div>
        </div>
        <div className="note-box">{it.account.openingNote}</div>
      </Modal>
    </form>
  )
}
