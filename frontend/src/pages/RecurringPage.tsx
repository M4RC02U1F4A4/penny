import { Fragment, useState, type CSSProperties, type FormEvent, type ReactNode } from 'react'
import { ArrowLeftRight, CalendarClock, Check, History, Minus, Plus, Trash2 } from 'lucide-react'
import { ApiError, del, post, toApiError } from '../api/client'
import { useAccounts, useCategories, useMerchants, useOccurrences, useSeries, useWrite, writes } from '../api/queries'
import type { Account, Category, Occurrence, Series } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { Panel } from '../components/Shell'
import { errorText, fieldText, formErrorText, ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { onArchivedAccount, seriesTitle } from '../lib/series'
import { formatShortDay, today } from '../lib/dates'
import { formatCents, parseEuro } from '../lib/money'
import { describeSchedule, scheduleDay } from '../lib/schedule'
import { AccountSelect } from './TransactionPanel'
import { CategoryInput } from '../components/CategoryInput'
import { useConfirm } from '../components/Confirm'
import { Page, useCustomPanel } from './panels'
import { RecurringCostsCard } from './RecurringCosts'
import '../styles/recurring.css'
import { DateField } from '../components/DateField'


function SeriesIcon({ s, accounts, categories }: { s: Series; accounts: Account[]; categories: Category[] }) {
  if (s.kind === 'transfer') {
    const color = accounts.find((a) => a.id === s.to_account_id)?.color ?? '#d97706'
    return (
      <span className="ic" style={{ '--c': color } as CSSProperties}>
        <ArrowLeftRight />
      </span>
    )
  }
  const cat = categories.find((c) => c.id === s.category_id)
  return <Tinted color={cat ? categoryColor(cat, categories) : '#94a3b8'} icon={cat?.icon ?? 'repeat'} />
}

/** The amounts in it are .num, so hiding the amounts blurs them. */
function scheduleLine(s: Series, accounts: Account[]): ReactNode {
  const parts: ReactNode[] = [describeSchedule(s)]
  if (s.kind === 'transfer') {
    parts.push(ui.recurring.transfer)
    if (s.fee > 0)
      parts.push(
        <>
          {ui.recurring.fee} <span className="num">{formatCents(s.fee)}</span>
        </>,
      )
  } else parts.push(accountName(accounts, s.account_id))
  return parts.map((p, i) => (
    <Fragment key={i}>
      {i > 0 && ' · '}
      {p}
    </Fragment>
  ))
}

function ConfirmRow({ o, s, accounts, categories }: { o: Occurrence; s: Series; accounts: Account[]; categories: Category[] }) {
  // What the series says now, until it is typed over (issue #254).
  const [typed, setTyped] = useState<string | null>(null)
  const amount = typed ?? formatCents(s.amount, { currency: true })
  // The day it posts, after the weekend shift (issue #231).
  const [picked, setDate] = useState<string | null>(null)
  const date = picked ?? o.date
  const [error, setError] = useState<string | null>(null)
  const confirm = useWrite(async () => {
    const cents = parseEuro(amount)
    if (cents === null || cents === 0) throw new ApiError(422, 'validation_failed', '')
    // An expense stays one also when typed without its minus, which an
    // iPhone's keypad does not have (issue #253).
    return post(`/occurrences/${o.id}/confirm`, { amount: s.amount < 0 ? -Math.abs(cents) : Math.abs(cents), date })
  })
  const skip = useWrite(() => post(`/occurrences/${o.id}/skip`))
  const fail = (e: unknown) => setError(errorText(e))
  return (
    <div className="rc-confirm">
      <SeriesIcon s={s} accounts={accounts} categories={categories} />
      <div className="rc-main">
        <b>{seriesTitle(s, accounts)}</b>
        <small>
          {formatShortDay(o.date)} · {ui.recurring.expected} <span className="num">{formatCents(s.amount)}</span>
        </small>
        {error && <small className="down">{error}</small>}
      </div>
      <input className="input num rc-amount" aria-label={ui.form.amount} value={amount} onChange={(e) => setTyped(e.target.value)} />
      <DateField className="rc-date" aria-label={ui.form.date} value={date} onChange={setDate} />
      <button type="button" className="btn" disabled={skip.isPending} onClick={() => skip.mutate(undefined, { onError: fail })}>
        {ui.recurring.skip}
      </button>
      <button type="button" className="btn dark" disabled={confirm.isPending} onClick={() => confirm.mutate(undefined, { onError: fail })}>
        <Check />
        {ui.recurring.confirm}
      </button>
    </div>
  )
}

/** The next due date, posted before its day when the payment arrived early
 * (issue #273). */
function NextDue({ s }: { s: Series }) {
  const now = today()
  const next = (useOccurrences(s.id).data ?? []).find((o) => o.state === 'upcoming' && o.date === s.next_due)
  if (!next || next.date <= now) return null
  return <NextDueRow key={next.due_date} o={next} s={s} />
}

function NextDueRow({ o, s }: { o: Occurrence; s: Series }) {
  const [open, setOpen] = useState(false)
  const [amount, setAmount] = useState(formatCents(Math.abs(s.amount)))
  const [date, setDate] = useState(today())
  const [error, setError] = useState<string | null>(null)
  const save = useWrite(async () => {
    const cents = parseEuro(amount)
    if (cents === null || cents === 0 || !date) throw new ApiError(422, 'validation_failed', '')
    // The sign is the series', as on a confirmed one (issue #253).
    return post(`/recurring/${s.id}/occurrences`, { due_date: o.due_date, date, amount: s.amount < 0 ? -Math.abs(cents) : Math.abs(cents) })
  })
  const submit = () => {
    setError(null)
    save.mutate(undefined, { onError: (e) => setError(errorText(e)) })
  }
  return (
    <div className="field">
      <span className="label">{ui.recurring.nextDue}</span>
      <div className="rc-past">
        <div className="rc-past-row">
          <CalendarClock className="faint" />
          <span>{formatShortDay(o.date)}</span>
          <span className="rc-past-end">
            <button type="button" className="btn" aria-expanded={open} onClick={() => setOpen(!open)}>
              {open ? ui.actions.cancel : ui.recurring.arrived}
            </button>
          </span>
        </div>
        {open && (
          // Enter posts the due date, it does not save the series around it.
          <div className="rc-early" onKeyDown={(e) => {
            if (e.key !== 'Enter' || !(e.target instanceof HTMLInputElement)) return
            e.preventDefault()
            if (!save.isPending) submit()
          }}>
            <small className="muted">{ui.recurring.arrivedHelp}</small>
            <input className="input num" inputMode="decimal" aria-label={ui.form.amount} value={amount} onChange={(e) => setAmount(e.target.value)} />
            <DateField aria-label={ui.form.date} value={date} onChange={setDate} />
            <button type="button" className="btn dark" disabled={save.isPending} onClick={submit}>
              <Check />
              {ui.recurring.post}
            </button>
            {error && <span className="field-error">{error}</span>}
          </div>
        )}
      </div>
    </div>
  )
}

function PastList({ s }: { s: Series }) {
  const now = today()
  // Listed by the day each posts; posted by hand by its nominal due_date.
  const occ = (useOccurrences(s.id).data ?? []).filter((o) => o.date <= now)
  const post_ = useWrite((due: string) => post(`/recurring/${s.id}/occurrences`, { due_date: due }))
  if (occ.length === 0) return null
  return (
    <div className="field">
      <span className="label">{ui.recurring.past}</span>
      <div className="rc-past">
        {occ.slice(-6).map((o) => (
          <div className="rc-past-row" key={o.due_date}>
            {o.state === 'posted' ? <Check className="up" /> : <History className="faint" />}
            <span>{formatShortDay(o.date)}</span>
            {o.state === 'none' && <small className="faint">{ui.recurring.beforeCreation}</small>}
            <span className="rc-past-end">
              {o.state === 'none' && (
                <button type="button" className="btn" disabled={post_.isPending} onClick={() => post_.mutate(o.due_date)}>
                  {ui.recurring.post}
                </button>
              )}
              {o.state === 'posted' && (
                <span className="up small-text">
                  {ui.recurring.posted}
                  {o.amount !== null && (
                    <>
                      {' · '}
                      <span className="num">{formatCents(o.amount, { sign: s.kind !== 'transfer' && o.amount > 0 })}</span>
                    </>
                  )}
                </span>
              )}
              {o.state === 'skipped' && <span className="faint small-text">{ui.recurring.skipped}</span>}
              {o.state === 'pending' && <span className="tag review">{ui.recurring.pending}</span>}
            </span>
          </div>
        ))}
      </div>
    </div>
  )
}

/** The panel of a series (id) or of a new one (null), on the live list. */
export function SeriesPanel({ id, onClose }: { id: string | null; onClose: () => void }) {
  const series = useSeries().data
  const s = (id && series?.find((x) => x.id === id)) || null
  const accounts = useAccounts().data ?? []
  const allAccounts = useAccounts(true).data ?? accounts
  const categories = useCategories().data ?? []
  const merchants = useMerchants().data ?? []
  const [kind, setKind] = useState<'transaction' | 'transfer'>(s?.kind === 'transfer' ? 'transfer' : 'transaction')
  const [account, setAccount] = useState(s?.account_id ?? '')
  const [to, setTo] = useState(s?.to_account_id ?? '')
  // The amount has no sign: income or expense is a choice, because an
  // iPhone's keypad has no minus (issue #253).
  const [income, setIncome] = useState(s?.kind === 'transaction' && s.amount > 0)
  const [amount, setAmount] = useState(s ? formatCents(Math.abs(s.amount)) : '')
  const [fee, setFee] = useState(s && s.fee > 0 ? formatCents(s.fee) : '')
  const [category, setCategory] = useState(s?.category_id ?? '')
  const [description, setDescription] = useState(s?.description ?? '')
  // null until the field is changed: the series keeps its merchant, shown
  // once the list of merchants has arrived.
  const [merchant, setMerchant] = useState<string | null>(null)
  const merchantText = merchant ?? merchants.find((m) => m.id === s?.merchant_id)?.name ?? ''
  const [everyN, setEveryN] = useState(String(s?.every_n ?? 1))
  const [unit, setUnit] = useState(s?.unit ?? 'month')
  const [shift, setShift] = useState<Series['weekend_shift']>(s?.weekend_shift ?? 'none')
  const [start, setStart] = useState(s?.start_date ?? today())
  const [end, setEnd] = useState(s?.end_date ?? '')
  const [active, setActive] = useState(s?.active ?? true)
  const [autoPost, setAutoPost] = useState(s?.auto_post ?? true)
  const [error, setError] = useState<ApiError | null>(null)
  const [local, setLocal] = useState<Record<string, string>>({})

  const save = useWrite(async () => {
    const cents = parseEuro(amount)
    const feeCents = fee.trim() ? parseEuro(fee) : 0
    const bad: Record<string, string> = {}
    if (cents === null || cents === 0) bad.amount = fieldText('invalid')
    if (feeCents === null) bad.fee = fieldText('invalid')
    if (!start) bad.start_date = fieldText('required')
    setLocal(bad)
    if (Object.keys(bad).length) throw new ApiError(422, 'validation_failed', '')
    const common = {
      kind, account_id: account, every_n: Number(everyN) || 0, unit, start_date: start,
      end_date: end || null, active, auto_post: autoPost,
      // Daily series do not move off the weekend (issue #231).
      weekend_shift: unit === 'day' ? 'none' : shift,
      ...(s && s.start_date !== start ? { anchor_date: start } : {}),
    }
    const body =
      kind === 'transfer'
        ? { ...common, to_account_id: to || null, amount: Math.abs(cents!), fee: feeCents ?? 0 }
        : { ...common, amount: income ? Math.abs(cents!) : -Math.abs(cents!), description, category_id: category || null, ...(merchant === null ? {} : merchant.trim() ? { merchant: merchant.trim() } : { merchant_id: null }) }
    return s ? writes.updateSeries({ id: s.id, ...body }) : writes.createSeries(body)
  })
  const remove = useWrite(() => del(`/recurring/${s!.id}`))
  const ask = useConfirm()
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    save.mutate(undefined, { onSuccess: onClose, onError: (x) => setError(toApiError(x)) })
  }
  const err = (f: string) => local[f] ?? (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  /** The error under a field, of the first of its names that has one. */
  const slot = (...fields: string[]) => {
    const text = fields.map(err).find(Boolean)
    return text && <span className="field-error">{text}</span>
  }
  const general = formErrorText(error, [
    'account_id', 'amount', 'every_n', 'unit', 'weekend_shift', 'start_date', 'anchor_date', 'end_date',
    ...(kind === 'transfer' ? ['to_account_id', 'fee'] : ['category_id', 'description', 'merchant']),
  ])
  const n = Number(everyN) || 1
  const units = ui.recurring.units

  // Deleted meanwhile: the panel is about to close.
  if (id && !s) return null
  return (
    <form className="panel-form" onSubmit={submit} noValidate>
      <Panel
        title={s ? (s.kind === 'transfer' ? ui.form.transfer : s.description || ui.recurring.new) : ui.recurring.new}
        icon={s ? <SeriesIcon s={s} accounts={accounts} categories={categories} /> : undefined}
        onClose={onClose}
        footer={
          <>
            {s ? (
              <span className="rc-del">
                <button type="button" className="btn danger" onClick={async () =>
                  (await ask({ title: ui.confirm.series(s.description || ui.form.transfer), body: ui.recurring.keepsPosted })) &&
                  remove.mutate(undefined, { onSuccess: onClose })
                }>
                  <Trash2 />
                  {ui.actions.delete}
                </button>
                <small className="faint">{ui.recurring.keepsPosted}</small>
              </span>
            ) : (
              <span />
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {ui.actions.save}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        <div className="seg wide" role="group">
          <button type="button" aria-pressed={kind === 'transaction' && !income} onClick={() => { setKind('transaction'); setIncome(false) }}>
            <Minus />
            {ui.form.expense}
          </button>
          <button type="button" aria-pressed={kind === 'transaction' && income} onClick={() => { setKind('transaction'); setIncome(true) }}>
            <Plus />
            {ui.form.income}
          </button>
          <button type="button" aria-pressed={kind === 'transfer'} onClick={() => setKind('transfer')}>
            <ArrowLeftRight />
            {ui.form.transfer}
          </button>
        </div>
        {kind === 'transfer' ? (
          <>
            <div className="row2">
              <div className="field">
                <label htmlFor="s-from">{ui.form.from}</label>
                <AccountSelect id="s-from" value={account} onChange={setAccount} accounts={accounts} all={allAccounts} exclude={to} />
                {slot('account_id')}
              </div>
              <div className="field">
                <label htmlFor="s-to">{ui.form.to}</label>
                <AccountSelect id="s-to" value={to} onChange={setTo} accounts={accounts} all={allAccounts} exclude={account} />
                {err('to_account_id') && <span className="field-error">{err('to_account_id')}</span>}
              </div>
            </div>
            <div className="row2">
              <div className="field">
                <label htmlFor="s-amount">{ui.form.amount}</label>
                <input id="s-amount" className="input num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
                {err('amount') && <span className="field-error">{err('amount')}</span>}
              </div>
              <div className="field">
                <label htmlFor="s-fee">{ui.form.fee}</label>
                <input id="s-fee" className="input num" inputMode="decimal" value={fee} onChange={(e) => setFee(e.target.value)} placeholder="0,00" />
                {slot('fee')}
              </div>
            </div>
          </>
        ) : (
          <>
            <div className="row2">
              <div className="field">
                <label htmlFor="s-acc">{ui.form.account}</label>
                <AccountSelect id="s-acc" value={account} onChange={setAccount} accounts={accounts} all={allAccounts} />
                {err('account_id') && <span className="field-error">{err('account_id')}</span>}
              </div>
              <div className="field">
                <label htmlFor="s-amount">{ui.recurring.expectedAmount}</label>
                <input id="s-amount" className={`input num ${income ? 'up' : ''}`} inputMode="decimal" value={amount}
                  onChange={(e) => setAmount(e.target.value)} placeholder="0,00" />
                {err('amount') && <span className="field-error">{err('amount')}</span>}
              </div>
            </div>
            <div className="row2 one-on-phone">
              <div className="field">
                <label htmlFor="s-cat">{ui.form.category}</label>
                <CategoryInput id="s-cat" value={category} onChange={setCategory} categories={categories} />
                {slot('category_id')}
              </div>
              <div className="field">
                <label htmlFor="s-desc">{ui.form.description}</label>
                <input id="s-desc" className="input" value={description} onChange={(e) => setDescription(e.target.value)} />
                {slot('description')}
              </div>
            </div>
            <div className="field">
              <label htmlFor="s-mer">{ui.form.merchant}</label>
              <input id="s-mer" className="input" list="s-merchants" value={merchantText} onChange={(e) => setMerchant(e.target.value)} />
              <datalist id="s-merchants">
                {merchants.map((m) => (
                  <option key={m.id} value={m.name} />
                ))}
              </datalist>
              {slot('merchant')}
            </div>
          </>
        )}
        <div className="field">
          <span className="label">{ui.recurring.repeat}</span>
          <div className="rc-repeat">
            <input className="input num" inputMode="numeric" aria-label={ui.recurring.repeat} value={everyN} onChange={(e) => setEveryN(e.target.value.replace(/\D/g, ''))} />
            <select className="input" value={unit} onChange={(e) => setUnit(e.target.value as Series['unit'])} aria-label={ui.recurring.repeat}>
              {(['day', 'week', 'month', 'year'] as const).map((u) => (
                <option key={u} value={u}>
                  {units[u]![n === 1 ? 0 : 1]}
                </option>
              ))}
            </select>
            <span className="input rc-day">{scheduleDay({ unit, anchor_date: start }) ?? '—'}</span>
          </div>
          {slot('every_n', 'unit')}
        </div>
        {unit !== 'day' && (
          <div className="field">
            <label htmlFor="s-shift">{ui.recurring.weekendShift}</label>
            <select id="s-shift" className="input" value={shift} onChange={(e) => setShift(e.target.value as Series['weekend_shift'])}>
              {(['none', 'previous_friday', 'next_monday'] as const).map((v) => (
                <option key={v} value={v}>
                  {ui.recurring.weekendOptions[v]}
                </option>
              ))}
            </select>
            {slot('weekend_shift')}
          </div>
        )}
        <div className="row2">
          <div className="field">
            <label htmlFor="s-start">{ui.recurring.start}</label>
            <DateField id="s-start" value={start} onChange={setStart} />
            {slot('start_date', 'anchor_date')}
          </div>
          <div className="field">
            <label htmlFor="s-end">{ui.recurring.end}</label>
            <DateField id="s-end" value={end} onChange={setEnd} />
            {err('end_date') && <span className="field-error">{err('end_date')}</span>}
          </div>
        </div>
        <div className="seg wide" role="group">
          <button type="button" aria-pressed={active} onClick={() => setActive(true)}>
            {ui.recurring.active}
          </button>
          <button type="button" aria-pressed={!active} onClick={() => setActive(false)}>
            {ui.recurring.pausedBtn}
          </button>
        </div>
        <label className="toggle-row">
          <input type="checkbox" role="switch" className="switch" checked={autoPost} onChange={(e) => setAutoPost(e.target.checked)} />
          <span>
            <b>{ui.recurring.autoPost}</b>
            <small className="muted">{autoPost ? ui.recurring.autoOn : ui.recurring.autoOff}</small>
          </span>
        </label>
        {s && <NextDue s={s} />}
        {s && <PastList s={s} />}
      </Panel>
    </form>
  )
}

export function RecurringPage() {
  const seriesQ = useSeries()
  const series = seriesQ.data ?? []
  const accounts = useAccounts(true).data ?? []
  const categories = useCategories().data ?? []
  const panel = useCustomPanel()
  const [openId, setOpenId] = useState<string | null>(null)
  const open = (s: Series | null) => {
    setOpenId(s?.id ?? null)
    panel.open(<SeriesPanel key={s?.id ?? 'new'} id={s?.id ?? null} onClose={() => { setOpenId(null); panel.close() }} />)
  }
  const pending = series.flatMap((s) => s.pending.map((o) => ({ o, s }))).sort((a, b) => (a.o.date < b.o.date ? -1 : 1))
  // The server posts nothing while an account of it is archived (issue #244).
  const running = (s: Series) => s.active && !onArchivedAccount(s, accounts)
  const sorted = [...series].sort((a, b) => {
    if (running(a) !== running(b)) return running(a) ? -1 : 1
    return (a.next_due ?? '9999') < (b.next_due ?? '9999') ? -1 : 1
  })
  const autoCount = series.filter((s) => running(s) && s.auto_post).length
  return (
    <Page
      title={ui.recurring.title}
      phone={{ primary: { label: ui.recurring.new, onClick: () => open(null) } }}
      actions={
        <button type="button" className="btn dark" onClick={() => open(null)}>
          <Plus />
          {ui.recurring.new}
        </button>
      }
    >
      <RecurringCostsCard series={series} accounts={accounts} categories={categories} onOpen={open} />
      <section>
        <div className="rc-hd">
          <h2>{ui.recurring.toConfirm}</h2>
          <span className="muted">{ui.recurring.toConfirmHelp}</span>
        </div>
        <div className="card rc-list">
          {seriesQ.isError ? <LoadError error={seriesQ.error} /> : pending.length === 0 && !seriesQ.isLoading && <div className="empty">{ui.recurring.nothingToConfirm}</div>}
          {pending.map(({ o, s }) => (
            <ConfirmRow key={o.id} o={o} s={s} accounts={accounts} categories={categories} />
          ))}
        </div>
      </section>
      <section>
        <div className="rc-hd">
          <h2>{ui.recurring.all}</h2>
          <span className="muted">{ui.recurring.counts(series.length, autoCount)}</span>
        </div>
        <div className="card rc-table-card">
          {seriesQ.isError ? (
            <LoadError error={seriesQ.error} />
          ) : series.length === 0 ? (
            <div className="empty">{ui.recurring.none}</div>
          ) : (
            <table className="rc-table">
              <thead>
                <tr>
                  <th />
                  <th>{ui.recurring.cols.series}</th>
                  <th>{ui.recurring.cols.next}</th>
                  <th className="right">{ui.recurring.cols.amount}</th>
                  <th>{ui.recurring.cols.posting}</th>
                </tr>
              </thead>
              <tbody>
                {sorted.map((s) => (
                  <tr key={s.id} className={`${openId === s.id ? 'selected' : ''} ${running(s) ? '' : 'paused'}`} onClick={() => open(s)}>
                    <td>
                      <SeriesIcon s={s} accounts={accounts} categories={categories} />
                    </td>
                    <td className="rc-name">
                      <b><button type="button" className="row-open">{seriesTitle(s, accounts)}</button></b>
                      <small>{scheduleLine(s, accounts)}</small>
                    </td>
                    <td>{s.next_due ? formatShortDay(s.next_due) : '—'}</td>
                    <td className="right">
                      <Money cents={s.amount} sign={s.kind !== 'transfer' && s.amount > 0} tone={s.kind === 'transfer' ? 'plain' : 'income'} className="strong" />
                    </td>
                    <td>
                      {!s.active ? (
                        <span className="tag">{ui.recurring.paused}</span>
                      ) : !running(s) ? (
                        <span className="tag">{ui.recurring.accountArchived}</span>
                      ) : s.auto_post ? (
                        <span className="tag auto">{ui.recurring.automatic}</span>
                      ) : (
                        <span className="tag review">{ui.recurring.manual}</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </section>
    </Page>
  )
}
