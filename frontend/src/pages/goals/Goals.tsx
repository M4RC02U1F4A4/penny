import { useState, type CSSProperties, type FormEvent } from 'react'
import { Archive, ArchiveRestore, Minus, Plus, Trash2 } from 'lucide-react'
import { ApiError, toApiError } from '../../api/client'
import { useAccounts, useGoals, useWrite, writes } from '../../api/queries'
import type { Account, Goal, GoalInput } from '../../api/types'
import { Tinted } from '../../components/CategoryPill'
import { useConfirm } from '../../components/Confirm'
import { DateField } from '../../components/DateField'
import { COLORS, Icon } from '../../components/Icon'
import { LoadError } from '../../components/LoadError'
import { Modal } from '../../components/Modal'
import { fieldText, formErrorText, ui } from '../../i18n'
import { formatMonthYear, parse, today } from '../../lib/dates'
import { freeOf, goalShare, goalStatus, goalWhere } from '../../lib/goals'
import { formatCents, parseEuro } from '../../lib/money'
import '../../styles/goals.css'

/** The icons a goal can take, from the accounts' set. */
export const GOAL_ICONS = ['piggy-bank', 'plane', 'car', 'house', 'gift', 'heart', 'graduation-cap', 'laptop', 'vault', 'baby']

const eur = (v: number) => formatCents(v, { currency: true })

/** A goal's bar: what is saved, and where it should be today. */
function GoalBar({ g }: { g: Goal }) {
  return (
    <div className="gl-bar">
      <i style={{ width: `${goalShare(g)}%`, background: g.color }} />
      {g.expected_bp !== null && g.status !== 'reached' && <s style={{ left: `${g.expected_bp / 100}%` }} />}
    </div>
  )
}

/** One goal in the Budget page's card (frame 79A). */
function GoalItem({ g, accounts, onOpen }: { g: Goal; accounts: Account[]; onOpen: () => void }) {
  const st = goalStatus(g)
  return (
    <button type="button" className={`gl ${g.archived ? 'archived' : ''}`} onClick={onOpen}>
      <div className="gl-h">
        <Tinted color={g.color} icon={g.icon} square />
        <div className="gl-name">
          <b>{g.name}</b>
          <small>{goalWhere(g, accounts, parse(today()).y)}</small>
        </div>
        <div className="gl-amt">
          <b className="num">{formatCents(g.saved)}</b>
          <small className="num">
            {ui.goals.of} {formatCents(g.target)}
          </small>
        </div>
      </div>
      <GoalBar g={g} />
      <div className="gl-st">
        <span className={st.tone}>
          {g.archived ? <span className="tag">{ui.goals.doneTag}</span> : st.tone && <i className={`dot ${st.tone === 'amb' ? 'amb' : ''}`} />}
          {!g.archived && st.text}
        </span>
        {g.missing > 0 && !g.archived && <b className="num">{ui.goals.missing(eur(g.missing))}</b>}
      </div>
    </button>
  )
}

/** The «Obiettivi» card of the Budget page (frame 79A, issue #237). */
export function GoalsCard() {
  const [all, setAll] = useState(false)
  const goalsQ = useGoals({ archived: all })
  const accounts = useAccounts(true).data ?? []
  const [dialog, setDialog] = useState<{ goal?: Goal } | null>(null)
  const goals = goalsQ.data ?? []
  return (
    <div className="card ev-card gl-card">
      <div className="bud-hd">
        <h2>{ui.goals.title}</h2>
        <small>{ui.goals.hint}</small>
      </div>
      {goalsQ.isError && <LoadError error={goalsQ.error} />}
      {goals.map((g) => (
        <GoalItem key={g.id} g={g} accounts={accounts} onOpen={() => setDialog({ goal: g })} />
      ))}
      <button type="button" className="ev-add" onClick={() => setDialog({})}>
        <Plus />
        {ui.goals.new}
      </button>
      {goals.some((g) => g.due) && <p className="faint small gl-note">{ui.goals.note}</p>}
      <button type="button" className="ev-more" onClick={() => setAll(!all)}>
        {all ? ui.goals.hideDone : ui.goals.showDone}
      </button>
      {dialog && <GoalDialog goal={dialog.goal} onClose={() => setDialog(null)} />}
    </div>
  )
}

/** New goal or the edit of one (frame 79A right). potAccount starts a new
 * goal as a pot in that account. */
export function GoalDialog({ goal, potAccount, onClose }: { goal?: Goal; potAccount?: string; onClose: () => void }) {
  const accounts = (useAccounts().data ?? []).filter((a) => !a.archived || goal?.account_ids.includes(a.id) || goal?.account_id === a.id)
  const others = (useGoals().data ?? []).filter((g) => g.id !== goal?.id && g.kind === 'accounts' && !g.archived)
  const [name, setName] = useState(goal?.name ?? '')
  const [target, setTarget] = useState(goal ? formatCents(goal.target) : '')
  const [due, setDue] = useState(goal?.due ?? '')
  const [kind, setKind] = useState<'accounts' | 'pot'>(goal?.kind ?? (potAccount ? 'pot' : 'accounts'))
  const [picked, setPicked] = useState<string[]>(goal?.account_ids ?? [])
  const [since, setSince] = useState(goal?.since ?? '')
  const [fromDay, setFromDay] = useState(!!goal?.since)
  const [pot, setPot] = useState(goal?.account_id ?? potAccount ?? '')
  const [icon, setIcon] = useState(goal?.icon ?? 'piggy-bank')
  const [color, setColor] = useState(goal?.color ?? '#4da568')
  const [error, setError] = useState<ApiError | null>(null)
  const save = useWrite((body: GoalInput) => (goal ? writes.updateGoal({ id: goal.id, ...body }) : writes.createGoal(body)))
  const remove = useWrite(() => writes.deleteGoal(goal!.id))
  const ask = useConfirm()
  const fail = (x: unknown) => setError(toApiError(x))
  const takenBy = (id: string) => others.find((g) => g.account_ids.includes(id))?.name
  const cash = accounts.filter((a) => a.kind === 'cash')
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = parseEuro(target)
    if (cents === null || cents <= 0) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'target', code: 'invalid' }]))
    const body: GoalInput = { name: name.trim(), target: cents, due: due || null, icon, color }
    if (kind === 'accounts') {
      body.account_ids = picked
      body.since = fromDay && since ? since : null
    }
    if (!goal) {
      body.kind = kind
      if (kind === 'pot') body.account_id = pot || undefined
    }
    save.mutate(body, { onSuccess: onClose, onError: fail })
  }
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  // A refusal of the data names its field too: shown once, under it.
  const slots = ['name', 'target', 'account_ids', 'account_id', 'since']
  const general = slots.some((f) => error?.fieldCode(f)) ? null : formErrorText(error, slots)
  const toggle = (id: string) => setPicked(picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id])
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={goal ? ui.goals.editTitle : ui.goals.newTitle}
        icon={<Tinted color={color} icon={icon} square />}
        onClose={onClose}
        width={460}
        footer={
          <>
            {goal && (
              <>
                <button type="button" className="btn danger note-left"
                  onClick={async () =>
                    (await ask({ title: ui.goals.confirmDelete(goal.name), body: ui.goals.confirmDeleteBody })) &&
                    remove.mutate(undefined, { onSuccess: onClose, onError: fail })
                  }>
                  <Trash2 />
                  {ui.actions.delete}
                </button>
                <button type="button" className="btn" onClick={async () =>
                  (goal.archived || (await ask({ title: ui.goals.confirmDone(goal.name), body: ui.goals.confirmDoneBody, action: ui.goals.done, icon: 'archive' }))) &&
                  save.mutate({ archived: !goal.archived }, { onSuccess: onClose, onError: fail })
                }>
                  {goal.archived ? <ArchiveRestore /> : <Archive />}
                  {goal.archived ? ui.goals.reopen : ui.goals.done}
                </button>
              </>
            )}
            {!goal && (
              <button type="button" className="btn" onClick={onClose}>
                {ui.actions.cancel}
              </button>
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {goal ? ui.actions.save : ui.goals.create}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        <div className="field">
          <label htmlFor="g-name">{ui.goals.name}</label>
          <input id="g-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus={!goal} />
          {err('name') && <span className="field-error">{err('name')}</span>}
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="g-target">{ui.goals.target}</label>
            <input id="g-target" className="input num" inputMode="decimal" placeholder="0,00" value={target} onChange={(e) => setTarget(e.target.value)} />
            {err('target') && <span className="field-error">{err('target')}</span>}
          </div>
          <div className="field">
            <label htmlFor="g-due">{ui.goals.due}</label>
            <DateField id="g-due" value={due} onChange={setDue} />
          </div>
        </div>
        <div className="field">
          <span className="label">{ui.goals.where}</span>
          {!goal && (
            <div className="seg gl-kind" role="group">
              <button type="button" aria-pressed={kind === 'accounts'} onClick={() => setKind('accounts')}>{ui.goals.kindAccounts}</button>
              <button type="button" aria-pressed={kind === 'pot'} onClick={() => setKind('pot')}>{ui.goals.kindPot}</button>
            </div>
          )}
          <span className="faint small">{kind === 'accounts' ? ui.goals.kindAccountsHelp : ui.goals.kindPotHelp}</span>
        </div>
        {kind === 'accounts' ? (
          <>
            <div className="field">
              <span className="label">{ui.goals.accounts}</span>
              <div className="gl-opts">
                {accounts.map((a) => {
                  const taken = takenBy(a.id)
                  return (
                    <label key={a.id} className={`gl-opt ${picked.includes(a.id) ? 'on' : ''} ${taken ? 'off' : ''}`}>
                      <input type="checkbox" checked={picked.includes(a.id)} disabled={!!taken} onChange={() => toggle(a.id)} />
                      <span>
                        {a.name}
                        {taken && <small>{ui.goals.takenBy(taken)}</small>}
                      </span>
                      <span className="num v">{formatCents(a.balance)}</span>
                    </label>
                  )
                })}
              </div>
              {err('account_ids') && <span className="field-error">{err('account_ids')}</span>}
            </div>
            <div className="field">
              <span className="label">{ui.goals.counts}</span>
              <div className="gl-opts">
                <label className={`gl-opt ${!fromDay ? 'on' : ''}`}>
                  <input type="radio" name="g-counts" checked={!fromDay} onChange={() => setFromDay(false)} />
                  <span>{ui.goals.countAll}</span>
                </label>
                <label className={`gl-opt ${fromDay ? 'on' : ''}`}>
                  <input type="radio" name="g-counts" checked={fromDay} onChange={() => { setFromDay(true); if (!since) setSince(today()) }} />
                  <span>
                    {ui.goals.countFrom}
                    <small>{ui.goals.countFromHint}</small>
                  </span>
                </label>
                {fromDay && <DateField id="g-since" value={since} onChange={setSince} aria-label={ui.goals.countFrom} />}
              </div>
            </div>
          </>
        ) : (
          <div className="field">
            <label htmlFor="g-pot">{ui.goals.potAccount}</label>
            <select id="g-pot" className="input" value={pot} disabled={!!goal} onChange={(e) => setPot(e.target.value)}>
              <option value="" />
              {cash.map((a) => (
                <option key={a.id} value={a.id}>{a.name}</option>
              ))}
            </select>
            {err('account_id') && <span className="field-error">{err('account_id')}</span>}
          </div>
        )}
        <div className="field">
          <span className="label">{ui.goals.icon}</span>
          <div className="ev-icons gl-icons">
            {GOAL_ICONS.map((i) => (
              <button type="button" key={i} className="tile" aria-pressed={i === icon} aria-label={i} onClick={() => setIcon(i)}>
                <Icon name={i} />
              </button>
            ))}
          </div>
        </div>
        <div className="field">
          <span className="label">{ui.goals.color}</span>
          <div className="swatches">
            {COLORS.map((c) => (
              <button type="button" key={c} className="swatch" style={{ '--c': c } as CSSProperties} aria-pressed={c === color} aria-label={c} onClick={() => setColor(c)} />
            ))}
          </div>
        </div>
      </Modal>
    </form>
  )
}

/** «Metti» or «Togli» on a pot (frame 79B right). */
function MoveDialog({ pot, take, free, accountName, onClose }: { pot: Goal; take: boolean; free: number; accountName: string; onClose: () => void }) {
  const [amount, setAmount] = useState('')
  const [day, setDay] = useState(today())
  const [error, setError] = useState<ApiError | null>(null)
  const move = useWrite(writes.moveGoal)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = parseEuro(amount)
    if (cents === null || cents <= 0) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'amount', code: 'invalid' }]))
    move.mutate({ id: pot.id, date: day, amount: take ? -cents : cents }, { onSuccess: onClose, onError: (x) => setError(toApiError(x)) })
  }
  const err = error?.fieldCode('amount') ? fieldText(error.fieldCode('amount')) : undefined
  const general = err ? null : formErrorText(error, ['amount'])
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={take ? ui.goals.takeTitle : ui.goals.putTitle}
        icon={<Tinted color={pot.color} icon={pot.icon} square />}
        onClose={onClose}
        width={380}
        footer={
          <>
            <button type="button" className="btn" onClick={onClose}>
              {ui.actions.cancel}
            </button>
            <button type="submit" className="btn dark" disabled={move.isPending}>
              {take ? ui.goals.take : ui.goals.putTitle}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        <div className="field">
          <span className="label">{ui.goals.for}</span>
          <div className="input gl-for">{pot.name}</div>
        </div>
        <div className="field">
          <label htmlFor="m-amount">{ui.goals.amount}</label>
          <input id="m-amount" className="input num big-input" inputMode="decimal" placeholder="0,00" value={amount} onChange={(e) => setAmount(e.target.value)} autoFocus />
          {err && <span className="field-error">{err}</span>}
          <span className="faint small num">{take ? ui.goals.inPot(eur(pot.saved)) : ui.goals.freeOn(accountName, eur(free))}</span>
        </div>
        <div className="field">
          <label htmlFor="m-day">{ui.goals.day}</label>
          <DateField id="m-day" value={day} onChange={setDay} />
        </div>
      </Modal>
    </form>
  )
}

/** The pots of a cash account on its page (frame 79B): the split of its
 * balance, «Metti» and «Togli», and what is left free. Nothing without
 * pots. */
export function PotsCard({ account }: { account: Account }) {
  const pots = (useGoals({ account: account.id }).data ?? []).filter((p) => !p.archived)
  const [move, setMove] = useState<{ pot: Goal; take: boolean } | null>(null)
  const [dialog, setDialog] = useState<{ goal?: Goal } | null>(null)
  if (pots.length === 0) return null
  const free = freeOf(account.balance, pots)
  const total = Math.max(1, pots.reduce((s, p) => s + Math.max(0, p.saved), 0) + Math.max(0, free))
  return (
    <div className="card gl-pots">
      <div className="card-hd pad">
        <h2>{ui.goals.pots}</h2>
        <button type="button" className="btn" onClick={() => setDialog({})}>
          <Plus />
          {ui.goals.new}
        </button>
      </div>
      <div className="gl-split" aria-hidden>
        {pots.map((p) => p.saved > 0 && <i key={p.id} style={{ width: `${(p.saved / total) * 100}%`, background: p.color }} />)}
        {free > 0 && <i className="free" style={{ width: `${(free / total) * 100}%` }} />}
      </div>
      {pots.map((p) => {
        const st = goalStatus(p)
        return (
          <div className="gl-pot" key={p.id}>
            <button type="button" className="gl-pot-main" onClick={() => setDialog({ goal: p })}>
              <Tinted color={p.color} icon={p.icon} square />
              <span className="gl-name">
                <b>{p.name}</b>
                <small className={st.tone}>{[p.due ? ui.goals.by(formatMonthYear(p.due)) : ui.goals.noDate, st.text].filter(Boolean).join(' · ')}</small>
                <GoalBar g={p} />
              </span>
              <span className="gl-amt">
                <b className="num">{formatCents(p.saved)}</b>
                <small className="num">{ui.goals.of} {formatCents(p.target)}</small>
              </span>
            </button>
            <span className="gl-acts">
              <button type="button" className="chip v" onClick={() => setMove({ pot: p, take: false })}>
                <Plus />
                {ui.goals.put}
              </button>
              <button type="button" className="chip" disabled={p.saved <= 0} onClick={() => setMove({ pot: p, take: true })}>
                <Minus />
                {ui.goals.take}
              </button>
            </span>
          </div>
        )
      })}
      <div className={`gl-free ${free < 0 ? 'neg' : ''}`}>
        <span>{free < 0 ? ui.goals.freeNegative : ui.goals.free}</span>
        <b className={`num ${free < 0 ? 'down' : ''}`}>{formatCents(free)}</b>
      </div>
      {move && <MoveDialog pot={move.pot} take={move.take} free={free} accountName={account.name} onClose={() => setMove(null)} />}
      {dialog && <GoalDialog goal={dialog.goal} potAccount={account.id} onClose={() => setDialog(null)} />}
    </div>
  )
}
