import { useState, type CSSProperties } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { ChevronLeft, Pencil, Plus, X } from 'lucide-react'
import { useAccounts, useCategories, useEvent, useEvents, useTransactions, useWrite, writes } from '../api/queries'
import type { BudgetEvent, Category } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { it } from '../i18n/it'
import { accountName } from '../lib/accounts'
import { formatDayMonth, today } from '../lib/dates'
import { eventSegments, eventWhen } from '../lib/events'
import { formatCents } from '../lib/money'
import { EventDialog, EventPicker } from './EventDialog'
import { Page, useTransactionPanel } from './panels'
import '../styles/budget.css'

/** The colour of a top category in an event's bar (grey: uncategorised). */
export function colorOf(categories: Category[]) {
  return (id: string | null) => {
    const c = categories.find((x) => x.id === id)
    return c ? categoryColor(c, categories) : '#94a3b8'
  }
}

function EventBar({ e, categories }: { e: BudgetEvent; categories: Category[] }) {
  return (
    <div className="ev-stack">
      {eventSegments(e, colorOf(categories)).map((s, i) => (
        <i key={i} style={{ width: `${s.width}%`, background: s.color }} />
      ))}
    </div>
  )
}

/** One event in the Budget page's column (frame 36). */
function EventItem({ e, categories, now }: { e: BudgetEvent; categories: Category[]; now: string }) {
  const left = e.amount - e.spent
  return (
    <Link to={`/budget/eventi/${e.id}`} className={`ev ${e.archived ? 'archived' : ''}`}>
      <div className="ev-h">
        <Tinted color={e.color} icon={e.icon} square />
        <div className="ev-name">
          <b>{e.name}</b>
          <small>{eventWhen(e, now)}</small>
        </div>
        {left < 0 ? <span className="tag carry-out">{it.events.over}</span> : <span className="tag">{it.events.count(e.transaction_count)}</span>}
      </div>
      <EventBar e={e} categories={categories} />
      <div className="ev-n">
        <span className="num">
          <b>{formatCents(e.spent)}</b> {it.budget.of} {formatCents(e.amount)}
        </span>
        <span>
          {left < 0 ? it.budget.overBy : it.budget.left} <span className={`num ${left < 0 ? 'down' : 'up'}`}>{formatCents(Math.abs(left))}</span>
        </span>
      </div>
      {e.categories.length > 0 && (
        <div className="ev-leg">
          {e.categories.filter((c) => c.spent > 0).slice(0, 4).map((c) => (
            <span key={c.category_id ?? 'none'}>
              <i style={{ background: colorOf(categories)(c.category_id) }} />
              {categories.find((x) => x.id === c.category_id)?.name ?? it.tx.uncategorised}
            </span>
          ))}
        </div>
      )}
    </Link>
  )
}

/** The "Eventi" column of the Budget page (frame 36): the events not
 * ended, and the others on request (issue #136). */
export function EventsColumn() {
  const [all, setAll] = useState(false)
  const eventsQ = useEvents(all)
  const categories = useCategories().data ?? []
  const [dialog, setDialog] = useState(false)
  const now = today()
  const events = (eventsQ.data ?? []).filter((e) => all || e.state !== 'ended')
  return (
    <div className="card ev-card">
      <div className="bud-hd">
        <h2>{it.events.title}</h2>
        <small>{it.events.hint}</small>
      </div>
      {eventsQ.isError && <LoadError error={eventsQ.error} />}
      {events.map((e) => (
        <EventItem key={e.id} e={e} categories={categories} now={now} />
      ))}
      <button type="button" className="ev-add" onClick={() => setDialog(true)}>
        <Plus />
        {it.events.new}
      </button>
      <button type="button" className="ev-more" onClick={() => setAll(!all)}>
        {all ? it.events.hideEnded : it.events.showEnded}
      </button>
      {dialog && <EventDialog onClose={() => setDialog(false)} />}
    </div>
  )
}

/** An event's own page (frame 38 left, phone frame 39 right). */
export function EventPage() {
  const { id } = useParams()
  const eventQ = useEvent(id)
  const e = eventQ.data
  const categories = useCategories().data ?? []
  const accounts = useAccounts(true).data ?? []
  const txs = useTransactions({ event: id }, 200, !!id)
  const items = txs.data?.pages.flatMap((p) => p.items) ?? []
  const [dialog, setDialog] = useState<'edit' | 'add' | null>(null)
  const removeTx = useWrite((txId: string) => writes.updateTransaction({ id: txId, event_id: null }))
  const openTx = useTransactionPanel()
  const navigate = useNavigate()
  const now = today()
  const color = colorOf(categories)
  const left = e ? e.amount - e.spent : 0

  return (
    <Page
      title={
        <span className="ev-title">
          <Link to="/budget" className="icon-btn" aria-label={it.events.back}>
            <ChevronLeft />
          </Link>
          {e?.name ?? it.events.title}
        </span>
      }
      actions={
        e && (
          <>
            <button type="button" className="btn" onClick={() => setDialog('edit')}>
              <Pencil />
              <span className="d-only">{it.budget.edit}</span>
            </button>
            <button type="button" className="btn dark" onClick={() => setDialog('add')}>
              <Plus />
              <span className="d-only">{it.events.add}</span>
            </button>
          </>
        )
      }
    >
      {eventQ.isError && <LoadError error={eventQ.error} />}
      {e && (
        <div className="ev-page">
          <div className="card ev-sum">
            <div className="ev-h">
              <Tinted color={e.color} icon={e.icon} square />
              <small className="muted">{eventWhen(e, now)}{e.archived && ` · ${it.events.archived}`}</small>
            </div>
            <div className="ev-stats">
              <div><small>{it.events.budget}</small><b className="num">{formatCents(e.amount)}</b></div>
              <div><small>{it.events.spent}</small><b className="num">{formatCents(e.spent)}</b></div>
              <div>
                <small>{left < 0 ? it.events.overBy : it.events.left}</small>
                <b className={`num ${left < 0 ? 'down' : 'up'}`}>{formatCents(Math.abs(left))}</b>
              </div>
            </div>
            <EventBar e={e} categories={categories} />
            <div className="ev-cats">
              {e.categories.map((c) => {
                const cat = categories.find((x) => x.id === c.category_id)
                return (
                  <div key={c.category_id ?? 'none'}>
                    <span className="ev-dot" style={{ '--c': color(c.category_id) } as CSSProperties} />
                    <span>{cat?.name ?? it.tx.uncategorised}</span>
                    <span className="num">{formatCents(c.spent)}</span>
                    <span className="num muted">{e.spent > 0 ? `${Math.round((c.spent / e.spent) * 100)}%` : ''}</span>
                  </div>
                )
              })}
            </div>
          </div>
          <div className="card ev-txs">
            <div className="bud-hd">
              <h2>
                {it.events.movements} <span className="muted">{e.transaction_count}</span>
              </h2>
              <small className="d-only">{it.events.removeHint}</small>
            </div>
            {txs.isSuccess && items.length === 0 && <div className="bud-empty">{it.events.none}</div>}
            {items.map((t) => {
              const cat = categories.find((x) => x.id === t.category_id)
              return (
                <div key={t.id} className="ev-tx">
                  <button type="button" className="ev-tx-main" onClick={() => openTx(t)}>
                    <span className="ev-day muted d-only">{formatDayMonth(t.date, Number(now.slice(0, 4)))}</span>
                    {cat ? <Tinted color={categoryColor(cat, categories)} icon={cat.icon} /> : <span className="ic" />}
                    <span className="ev-pick-main">
                      <b>{t.merchant_name || t.description || it.tx.uncategorised}</b>
                      <small className="muted">
                        <span className="ev-mdate">{formatDayMonth(t.date, Number(now.slice(0, 4)))} · </span>
                        {cat?.name ?? it.tx.uncategorised} · {accountName(accounts, t.account_id)}
                      </small>
                    </span>
                    <Money cents={t.amount} sign={t.amount > 0} tone="income" />
                  </button>
                  {t.split_id ? (
                    // A part follows its split: the split's panel changes its event.
                    <span className="icon-btn" aria-hidden />
                  ) : (
                    <button type="button" className="icon-btn" aria-label={it.events.remove} title={it.events.remove} onClick={() => removeTx.mutate(t.id)}>
                      <X />
                    </button>
                  )}
                </div>
              )
            })}
            {txs.hasNextPage && (
              <button type="button" className="btn ghost more" onClick={() => txs.fetchNextPage()} disabled={txs.isFetchingNextPage}>
                {it.actions.loadMore}
              </button>
            )}
          </div>
        </div>
      )}
      {e && dialog === 'edit' && <EventDialog event={e} onClose={() => setDialog(null)} onDeleted={() => navigate('/budget')} />}
      {e && dialog === 'add' && <EventPicker event={e} onClose={() => setDialog(null)} />}
    </Page>
  )
}
