import { useMemo, useState, type CSSProperties, type FormEvent } from 'react'
import { Archive, ArchiveRestore, Search, Trash2 } from 'lucide-react'
import { ApiError } from '../api/client'
import { useAccounts, useCategories, useEvents, useTransactions, useWrite, writes } from '../api/queries'
import type { BudgetEvent, EventInput } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { useConfirm } from '../components/Confirm'
import { COLORS, Icon } from '../components/Icon'
import { Modal } from '../components/Modal'
import { Money } from '../components/Money'
import { fieldText, formErrorText, ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { formatDayMonth, today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'
import { useDebounced } from '../lib/useDebounced'

/** The icons an event can take. */
export const EVENT_ICONS = ['plane', 'house', 'car', 'gift', 'heart', 'utensils', 'shirt', 'tag']

/** New event, or the edit of one (frame 38 right, frame 40 right). */
export function EventDialog({ event, onClose, onDeleted }: { event?: BudgetEvent; onClose: () => void; onDeleted?: () => void }) {
  const [name, setName] = useState(event?.name ?? '')
  const [amount, setAmount] = useState(event ? formatCents(event.amount) : '')
  const [start, setStart] = useState(event?.start ?? '')
  const [end, setEnd] = useState(event?.end ?? '')
  const [icon, setIcon] = useState(event?.icon ?? 'plane')
  const [color, setColor] = useState(event?.color ?? '#3b82f6')
  const [error, setError] = useState<ApiError | null>(null)
  const save = useWrite((body: EventInput) => (event ? writes.updateEvent({ id: event.id, ...body }) : writes.createEvent(body)))
  const remove = useWrite(() => writes.deleteEvent(event!.id))
  const ask = useConfirm()
  const fail = (x: unknown) => setError(x instanceof ApiError ? x : new ApiError(0, 'fallback', ''))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = parseEuro(amount)
    if (cents === null || cents < 0) return setError(new ApiError(422, 'validation_failed', '', [{ field: 'amount', code: 'invalid' }]))
    save.mutate({ name: name.trim(), amount: cents, start: start || null, end: end || null, icon, color }, { onSuccess: onClose, onError: fail })
  }
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  const general = formErrorText(error, ['name', 'amount', 'end'])
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={event ? ui.events.editTitle : ui.events.newTitle}
        icon={<Tinted color={color} icon={icon} square />}
        onClose={onClose}
        width={420}
        footer={
          <>
            {event && (
              <>
                <button type="button" className="btn danger note-left"
                  onClick={async () =>
                    (await ask({ title: ui.events.confirmDelete(event.name), body: ui.events.confirmDeleteBody(event.transaction_count) })) &&
                    remove.mutate(undefined, { onSuccess: () => (onDeleted ?? onClose)(), onError: fail })
                  }>
                  <Trash2 />
                  {ui.actions.delete}
                </button>
                <button type="button" className="btn" onClick={async () =>
                  (event.archived || (await ask({ title: ui.confirm.archiveEvent(event.name), body: ui.confirm.archiveEventBody, action: ui.events.archive, icon: 'archive' }))) &&
                  save.mutate({ archived: !event.archived }, { onSuccess: onClose, onError: fail })
                }>
                  {event.archived ? <ArchiveRestore /> : <Archive />}
                  {event.archived ? ui.events.reactivate : ui.events.archive}
                </button>
              </>
            )}
            {!event && (
              <button type="button" className="btn" onClick={onClose}>
                {ui.actions.cancel}
              </button>
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {event ? ui.actions.save : ui.events.create}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        <div className="field">
          <label htmlFor="e-name">{ui.events.name}</label>
          <input id="e-name" className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus={!event} />
          {err('name') && <span className="field-error">{err('name')}</span>}
        </div>
        <div className="field">
          <label htmlFor="e-amount">{ui.events.amount}</label>
          <input id="e-amount" className="input num" inputMode="decimal" placeholder="0,00" value={amount} onChange={(e) => setAmount(e.target.value)} />
          {err('amount') && <span className="field-error">{err('amount')}</span>}
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="e-from">{ui.events.from}</label>
            <input id="e-from" type="date" className="input" value={start} onChange={(e) => setStart(e.target.value)} />
          </div>
          <div className="field">
            <label htmlFor="e-to">{ui.events.to}</label>
            <input id="e-to" type="date" className="input" value={end} onChange={(e) => setEnd(e.target.value)} />
            {err('end') && <span className="field-error">{err('end')}</span>}
          </div>
        </div>
        <div className="field">
          <span className="label">{ui.events.icon}</span>
          <div className="ev-icons">
            {EVENT_ICONS.map((i) => (
              <button type="button" key={i} className="tile" aria-pressed={i === icon} aria-label={i} onClick={() => setIcon(i)}>
                <Icon name={i} />
              </button>
            ))}
          </div>
        </div>
        <div className="field">
          <span className="label">{ui.events.color}</span>
          <div className="swatches">
            {COLORS.map((c) => (
              <button type="button" key={c} className="swatch" style={{ '--c': c } as CSSProperties} aria-pressed={c === color} aria-label={c} onClick={() => setColor(c)} />
            ))}
          </div>
        </div>
        <div className="faint small">{ui.events.datesHelp}</div>
      </Modal>
    </form>
  )
}

/** "Aggiungi movimenti": the latest incomes and expenses of cash accounts,
 * searchable, to put in the event at once. */
export function EventPicker({ event, onClose }: { event: BudgetEvent; onClose: () => void }) {
  const [q, setQ] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const search = useDebounced(q)
  const query = useTransactions({ q: search, from: from || undefined, to: to || undefined }, 100)
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const events = useEvents(true).data ?? []
  const [picked, setPicked] = useState<string[]>([])
  const [error, setError] = useState<ApiError | null>(null)
  const add = useWrite(() => writes.addToEvent({ id: event.id, ids: picked }))
  const now = today()
  const cash = useMemo(() => new Set(accounts.filter((a) => a.kind === 'cash').map((a) => a.id)), [accounts])
  const items = (query.data?.pages.flatMap((p) => p.items) ?? []).filter(
    (t) => !t.transfer_id && !t.split_id && !t.cashback_of && !t.fee_cost_account_id && !!t.account_id && cash.has(t.account_id) && t.event_id !== event.id,
  )
  const toggle = (id: string) => setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : [...p, id]))
  return (
    <Modal
      title={ui.events.pickTitle(event.name)}
      onClose={onClose}
      width={520}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>
            {ui.actions.cancel}
          </button>
          <button type="button" className="btn dark" disabled={picked.length === 0 || add.isPending}
            onClick={() => add.mutate(undefined, { onSuccess: onClose, onError: (x) => setError(x instanceof ApiError ? x : null) })}>
            {ui.events.pickAdd(picked.length)}
          </button>
        </>
      }
    >
      {error && <div className="form-error">{formErrorText(error, [])}</div>}
      <label className="btn search ev-search">
        <Search />
        <input className="search-input" placeholder={ui.events.pickSearch} value={q} onChange={(e) => setQ(e.target.value)} autoFocus />
      </label>
      <div className="row2">
        <div className="field">
          <label htmlFor="ep-from">{ui.events.pickFrom}</label>
          <input id="ep-from" type="date" className="input" value={from} onChange={(e) => setFrom(e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="ep-to">{ui.events.pickTo}</label>
          <input id="ep-to" type="date" className="input" value={to} onChange={(e) => setTo(e.target.value)} />
        </div>
      </div>
      <div className="ev-pick">
        {items.map((t) => {
          const cat = categories.find((c) => c.id === t.category_id)
          return (
            <label key={t.id} className="ev-pick-row">
              <input type="checkbox" checked={picked.includes(t.id)} onChange={() => toggle(t.id)} />
              {cat ? <Tinted color={categoryColor(cat, categories)} icon={cat.icon} /> : <span className="ic" />}
              <span className="ev-pick-main">
                <b>{t.merchant_name || t.description || ui.tx.uncategorised}</b>
                <small className="muted">
                  {formatDayMonth(t.date, Number(now.slice(0, 4)))} · {accountName(accounts, t.account_id)}
                  {t.event_id && ' · '}
                  {t.event_id && <span className="faint">{ui.events.pickIn(events.find((x) => x.id === t.event_id)?.name ?? '')}</span>}
                </small>
              </span>
              <Money cents={t.amount} sign={t.amount > 0} tone="income" />
            </label>
          )
        })}
        {query.hasNextPage && (
          <button type="button" className="btn ghost more" onClick={() => query.fetchNextPage()} disabled={query.isFetchingNextPage}>
            {ui.actions.loadMore}
          </button>
        )}
      </div>
    </Modal>
  )
}
