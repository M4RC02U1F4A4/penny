import type { CSSProperties } from 'react'
import { Plus, X } from 'lucide-react'
import type { OwedShare } from '../../api/types'
import { avatarColor } from '../../components/Shell'
import { ui } from '../../i18n'
import { equalShare, type OwedDraft } from '../../lib/owed'
import { formatCents, parseEuro } from '../../lib/money'
import '../../styles/owed.css'

/** A person's initial on their colour. */
export function PersonDot({ name, small }: { name: string; small?: boolean }) {
  return (
    <span className={`owed-av ${small ? 'sm' : ''}`} style={{ '--c': avatarColor(name) } as CSSProperties} aria-hidden>
      {name.trim().charAt(0).toUpperCase() || '?'}
    </span>
  )
}

/** Who owes back a part of an expense (canvas frame 69, issue #200): a
 * row per person with what they owe, the shares already received or let go
 * as plain lines, and what is left to you. `total` is the expense, in
 * cents. */
export function OwedBox({ total, rows, onChange, closed, people, bad, error }: {
  total: number
  rows: OwedDraft[]
  onChange: (rows: OwedDraft[]) => void
  closed: OwedShare[]
  people: string[]
  bad: number[]
  error?: string
}) {
  const received = closed.filter((s) => s.status === 'received').reduce((n, s) => n + s.amount, 0)
  const forgiven = closed.filter((s) => s.status === 'forgiven').reduce((n, s) => n + s.amount, 0)
  const typed = rows.reduce((n, r) => n + Math.max(0, parseEuro(r.amount) ?? 0), 0)
  const yours = total - received - typed
  const set = (i: number, change: Partial<OwedDraft>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...change } : r)))
  const equal = () => {
    const each = equalShare(total - received - forgiven, rows.length)
    onChange(rows.map((r) => ({ ...r, amount: formatCents(each) })))
  }
  return (
    <div className="owed-box">
      {closed.map((s) => (
        <div key={s.id} className="owed-done">
          <PersonDot name={s.person} small />
          <span className="owed-name">{s.person}</span>
          <span className="muted num">{s.status === 'received' ? ui.owed.received(formatCents(s.amount)) : ui.owed.forgiven(formatCents(s.amount))}</span>
        </div>
      ))}
      {rows.map((r, i) => (
        <div key={i} className={`owed-row ${bad.includes(i) ? 'bad' : ''}`}>
          <PersonDot name={r.person} />
          <input className="input owed-person" aria-label={ui.owed.person} placeholder={ui.owed.person} list="owed-people" value={r.person}
            onChange={(e) => set(i, { person: e.target.value })} />
          <input className="input num owed-amount" inputMode="decimal" aria-label={ui.form.amount} placeholder="0,00" value={r.amount}
            onChange={(e) => set(i, { amount: e.target.value })} />
          <button type="button" className="icon-btn" aria-label={ui.owed.remove} onClick={() => onChange(rows.filter((_, j) => j !== i))}>
            <X />
          </button>
        </div>
      ))}
      <datalist id="owed-people">
        {people.map((p) => (
          <option key={p} value={p} />
        ))}
      </datalist>
      <div className="owed-acts">
        <button type="button" onClick={() => onChange([...rows, { person: '', amount: '' }])}>
          <Plus />
          {ui.owed.addPerson}
        </button>
        {rows.length > 0 && (
          <button type="button" onClick={equal}>
            {ui.owed.equal}
          </button>
        )}
      </div>
      <div className={`owed-yours ${yours < 0 ? 'down' : ''}`}>
        <span className="muted">{ui.owed.yours}</span>
        <b className="num">{formatCents(yours)}</b>
      </div>
      {error && <span className="field-error">{error}</span>}
    </div>
  )
}
