import { useState, type CSSProperties } from 'react'
import { Link, useNavigate } from 'react-router'
import { ChevronLeft, ChevronRight, Clock, Pencil, Plus, RotateCcw } from 'lucide-react'
import { useBudgetHistory, useBudgetReport, useBudgets, useCategories } from '../api/queries'
import type { Budget, BudgetStatus, Category } from '../api/types'
import { Tinted, categoryColor } from '../components/CategoryPill'
import { LoadError } from '../components/LoadError'
import { currentMonth, usePeriod, usePeriodState, PeriodBar } from '../components/period'
import { ui } from '../i18n'
import { budgetBar, carrySource, movementsOf, needsAttention, nextDue, otherBudgets, periodName, periodTag, sparkPeriods, type BudgetPeriod } from '../lib/budgets'
import { addMonths, cap, daysInMonth, formatDayMonth, formatMonthYear, monthName, parse, today } from '../lib/dates'
import { formatCents } from '../lib/money'
import { BudgetDialog } from './BudgetDialog'
import { EventsColumn } from './EventPage'
import { GoalsCard } from './goals/Goals'
import { Page } from './panels'
import '../styles/budget.css'

const monthLabel = (month: string) => cap(formatMonthYear(month))
const monthWord = (date: string) => monthName(parse(date).m)

/** The tone of a row's bar and caption. */
const tone = (s: BudgetStatus) => (s.status === 'over' || s.left < 0 ? 'red' : s.status === 'above_pace' ? 'amb' : '')

/** The small chart of a budget card (D3, issue #171): the last periods'
 * spending as bars, the amount available in each as a dotted line, red
 * when over, the current period in violet. From the same history as the
 * edit dialog. */
function BudgetSpark({ id, period }: { id: string; period: string }) {
  const n = sparkPeriods(period)
  const items = (useBudgetHistory(n > 0 ? id : undefined).data ?? []).slice(-n)
  if (n === 0 || items.length < 2) return null
  const top = Math.max(1, ...items.map((s) => Math.max(s.available, s.spent)))
  const h = (v: number) => `${Math.max(4, Math.round((Math.max(0, v) / top) * 100))}%`
  return (
    <div className="bud-spark" aria-hidden>
      <small>{ui.budget.spark[period]}</small>
      <div className="bud-spark-bars">
        {items.map((s) => (
          <div key={s.from} className="m" title={`${s.from}: ${formatCents(s.spent)} / ${formatCents(s.available)}`}>
            <span className="avl" style={{ bottom: h(s.available) }} />
            <span className={`sp ${s.left < 0 ? 'over' : s.status !== 'closed' ? 'now' : ''}`} style={{ height: h(s.spent) }} />
          </div>
        ))}
      </div>
    </div>
  )
}

/** A budget as a card (D3, issue #171): name, period and carry; the
 * amount spent of the available one with the small chart; the bar with
 * the recurring payments to come and today's mark; the caption and what
 * is left. Compact on the overview: no chart, no edit button. */
export function BudgetRow({ s, b, categories, onOpen, onEdit, compact }: {
  s: BudgetStatus
  b: Budget
  categories: Category[]
  onOpen: () => void
  onEdit?: () => void
  compact?: boolean
}) {
  const c = categories.find((x) => x.id === b.category_id)
  const bar = budgetBar(s)
  const t = tone(s)
  const next = nextDue(s.due, today())
  const from = s.carry_in !== 0 ? carrySource(b.period, s.from) : null
  const caption = () => {
    const pct = s.available > 0 ? Math.round((s.spent / s.available) * 100) : null
    const head = pct === null ? ui.budget.status[s.status] : `${pct}% · ${ui.budget.status[s.status]}`
    if (s.status === 'above_pace' && s.projected !== null && s.upcoming === 0)
      return <>{head} · {ui.budget.estimate} <span className="num">{formatCents(s.projected)}</span></>
    if (next && s.status !== 'closed')
      return <><Clock className="cap-ic" />{head} · {ui.budget.nextPayment} <span className="num">{formatCents(-next.amount)}</span> {ui.budget.on(String(parse(next.date).d))}</>
    return head
  }
  return (
    <div className={`bud-row ${t} ${b.archived ? 'archived' : ''} ${compact ? 'compact' : ''}`} role="button" tabIndex={0} onClick={onOpen}
      onKeyDown={(e) => e.key === 'Enter' && onOpen()}>
      <div className="bud-name">
        {c && <Tinted color={categoryColor(c, categories)} icon={c.icon} />}
        <div>
          <b>{c?.name ?? '—'}</b>
          <div className="bud-tags">
            <span className="tag">{periodTag(b.period as BudgetPeriod, s.from, s.to)}</span>
            {s.carry_in !== 0 && (
              <span className={`tag ${s.carry_in > 0 ? 'carry-in' : 'carry-out'}`}>
                <RotateCcw />
                <span className="num">{from && !compact ? ui.budget.carryFrom(formatCents(s.carry_in, { sign: true }), from) : formatCents(s.carry_in, { sign: true })}</span>
              </span>
            )}
            {b.archived && <span className="tag">{ui.budget.archived}</span>}
          </div>
        </div>
        {onEdit && (
          <button type="button" className="icon-btn bud-edit" aria-label={ui.budget.edit} title={ui.budget.edit}
            onClick={(e) => { e.stopPropagation(); onEdit() }}>
            <Pencil />
          </button>
        )}
      </div>
      <div className="bud-mid">
        <div className="bud-am">
          <b className="num">{formatCents(s.spent)}</b> <span>{ui.budget.of} {formatCents(s.available)}</span>
        </div>
        {!compact && <BudgetSpark id={b.id} period={b.period} />}
      </div>
      <div className="bud-bar">
        <div className="track">
          <span className={`fill ${t} ${bar.overFrom !== null || bar.soon > 0 ? 'cut' : ''}`} style={{ width: `${bar.overFrom ?? bar.fill}%` }} />
          {bar.overFrom !== null && <span className="over" style={{ left: `${bar.overFrom}%` }} />}
          {bar.soon > 0 && <span className="soon" style={{ left: `${bar.fill}%`, width: `${bar.soon}%` }} />}
          {bar.today !== null && <span className="today" style={{ left: `${bar.today}%` }} />}
        </div>
      </div>
      <div className="bud-ft">
        <div className={`cap ${t}`}>{caption()}</div>
        <div className="r">
          {s.left < 0 ? (
            <>{ui.budget.overBy} <span className="num down">{formatCents(-s.left)}</span></>
          ) : s.upcoming > 0 && s.status !== 'closed' ? (
            <>{ui.budget.afterRecurring} <span className="num">{formatCents(s.left - s.upcoming)}</span></>
          ) : (
            <>{ui.budget.left} <span className="num up">{formatCents(s.left)}</span></>
          )}
        </div>
      </div>
    </div>
  )
}

/** Budget (frame 36, variant A): category budgets as rows with a bar and a
 * mark for today (issue #135). */
export function BudgetPage() {
  const now = today()
  const current = now.slice(0, 7)
  // Remembered in this browser (issue #167).
  const [period, setPeriodOfPage] = usePeriodState(currentMonth, 'budget')
  const month = period.value
  const setMonth = (m: string) => setPeriodOfPage({ kind: 'month', value: m })
  const reportQ = useBudgetReport(month === current ? undefined : month)
  const budgets = useBudgets(true).data ?? []
  const categories = useCategories().data ?? []
  const [dialog, setDialog] = useState<{ budget?: Budget } | null>(null)
  const navigate = useNavigate()
  const { setPeriod } = usePeriod()
  const items = (reportQ.data ?? []).filter((s) => budgets.some((b) => b.id === s.budget_id))
  const isCurrent = month === current
  const [showArchived, setShowArchived] = useState(false)
  const others = otherBudgets(budgets, new Set(items.map((s) => s.budget_id)), now)
  const otherRow = (b: Budget, note: string) => {
    const c = categories.find((x) => x.id === b.category_id)
    return (
      <button type="button" key={b.id} className="bud-other" onClick={() => setDialog({ budget: b })}>
        {c && <Tinted color={categoryColor(c, categories)} icon={c.icon} />}
        <b>{c?.name ?? '—'}</b>
        <span className="tag">{periodTag(b.period as BudgetPeriod, b.start, b.end ?? b.start)}</span>
        <small className="muted">{note}</small>
        <Pencil />
      </button>
    )
  }
  const over = items.filter((s) => s.left < 0).length
  const above = items.filter((s) => s.status === 'above_pace').length
  const first = `${month}-01`
  const days = daysInMonth(parse(first).y, parse(first).m)
  const day = parse(now).d

  // The row's own period: a quarter or custom dates open as a range of
  // their own (issue #142).
  const openMovements = (b: Budget, s: BudgetStatus) => {
    const to = movementsOf(b.period as BudgetPeriod, s.from, s.to)
    if ('period' in to) {
      setPeriod(to.period)
      navigate(`/movimenti?category=${b.category_id}`)
    } else navigate(`/movimenti?category=${b.category_id}&from=${to.from}&to=${to.to}`)
  }

  return (
    <Page
      title={ui.budget.title}
      phone={{
        primary: { label: ui.budget.new, onClick: () => setDialog({}) },
        period: <PeriodBar value={{ kind: 'month', value: month }} onChange={(p) => setMonth(p.value)} monthsOnly />,
      }}
      actions={
        <>
          <div className="bud-month">
            <button type="button" className="icon-btn" aria-label={ui.budget.prev} onClick={() => setMonth(addMonths(first, -1).slice(0, 7))}>
              <ChevronLeft />
            </button>
            <span>{monthLabel(first)}</span>
            <button type="button" className="icon-btn" aria-label={ui.budget.next} disabled={isCurrent} onClick={() => setMonth(addMonths(first, 1).slice(0, 7))}>
              <ChevronRight />
            </button>
          </div>
          <button type="button" className="btn lav" onClick={() => setDialog({})}>
            <Plus />
            <span className="d-only">{ui.budget.new}</span>
          </button>
        </>
      }
    >
      <div className="bud-wrap with-events">
        <div className="bud-main">
          <div className="card bud-strip">
            <div>
              {isCurrent ? (
                <>
                  <div className="l">{ui.budget.dayOf(cap(monthWord(now)), day, days)}</div>
                  <div className="v">
                    {ui.budget.daysLeft(days - day)} <small>{ui.budget.toMonthEnd}</small>
                  </div>
                  <div className="month-bar"><i style={{ width: `${Math.round((day / days) * 100)}%` } as CSSProperties} /></div>
                </>
              ) : (
                <div className="v small">{ui.budget.closedMonth(monthLabel(first))}</div>
              )}
            </div>
            <div><div className="l"><i className="dot" />{ui.budget.onTrack}</div><div className="v">{items.length - over - above}</div></div>
            <div><div className="l"><i className="dot amb" />{ui.budget.abovePace}</div><div className="v">{above}</div></div>
            <div><div className="l"><i className="dot red" />{ui.budget.overMany}</div><div className="v down">{over}</div></div>
          </div>
          <div className="card bud-list">
            <div className="bud-hd">
              <h2>{ui.budget.byCategory}</h2>
              {isCurrent && <small className="d-only">{ui.budget.todayHint}</small>}
            </div>
            {items.length > 0 && (
              <div className="bud-legend d-only" aria-hidden>
                <span><i className="sp" />{ui.budget.legend.spent}</span>
                <span><i className="soon" />{ui.budget.legend.upcoming}</span>
                <span><i className="over" />{ui.budget.legend.over}</span>
                {isCurrent && <span><i className="today" />{ui.budget.legend.today}</span>}
                <span><i className="avl" />{ui.budget.legend.available}</span>
              </div>
            )}
            {reportQ.isError && <LoadError error={reportQ.error} />}
            {reportQ.isSuccess && items.length === 0 && (
              <div className="bud-empty">
                <b>{ui.budget.empty}</b>
                <span>{ui.budget.emptyHint}</span>
              </div>
            )}
            {items.length > 0 && (
              <div className="bud-grid">
                {items.map((s) => {
                  const b = budgets.find((x) => x.id === s.budget_id)!
                  return <BudgetRow key={s.budget_id} s={s} b={b} categories={categories} onOpen={() => openMovements(b, s)} onEdit={() => setDialog({ budget: b })} />
                })}
              </div>
            )}
            {others.upcoming.length > 0 && (
              <div className="bud-others">
                <div className="bud-sub">{ui.budget.later}</div>
                {others.upcoming.map((b) => otherRow(b, ui.budget.startsOn(periodName(b.period, b.start))))}
              </div>
            )}
            {others.archived.length > 0 && (
              <div className="bud-others">
                {showArchived && others.archived.map((b) => otherRow(b, ui.budget.archivedOn(formatDayMonth(b.archived_on ?? b.start, parse(now).y))))}
                <button type="button" className="ev-more" onClick={() => setShowArchived(!showArchived)}>
                  {showArchived ? ui.budget.hideArchived : ui.budget.showArchived}
                </button>
              </div>
            )}
          </div>
        </div>
        <div className="bud-side">
          <EventsColumn />
          <GoalsCard />
        </div>
      </div>
      {dialog && <BudgetDialog budget={dialog.budget} status={items.find((s) => s.budget_id === dialog.budget?.id)} onClose={() => setDialog(null)} />}
    </Page>
  )
}

/** The budgets of a month on the overview (frame 41, issue #137): the
 * counts, and only the budgets over or above their pace. */
export function OverviewBudgetsCard({ month }: { month: string }) {
  const current = today().slice(0, 7)
  const reportQ = useBudgetReport(month === current ? undefined : month)
  const budgets = useBudgets(true).data ?? []
  const categories = useCategories().data ?? []
  const navigate = useNavigate()
  const items = (reportQ.data ?? []).filter((s) => budgets.some((b) => b.id === s.budget_id))
  if (items.length === 0) return null
  const worry = needsAttention(items)
  const over = items.filter((s) => s.left < 0).length
  const above = items.filter((s) => s.status === 'above_pace').length
  const first = `${month}-01`
  const open = () => navigate('/budget')
  return (
    <div className="card ov-budgets">
      <div className="card-hd">
        <h2>
          {ui.budget.ofMonth(monthWord(first))}
          {month === current && <span className="muted ov-bud-day"> · {ui.budget.dayOfShort(parse(today()).d, daysInMonth(parse(first).y, parse(first).m))}</span>}
        </h2>
        <Link to="/budget" className="link">{ui.budget.all}</Link>
      </div>
      <div className="ov-bud-counts">
        <span><i className="dot" />{ui.budget.onTrack}<b>{items.length - over - above}</b></span>
        <span><i className="dot amb" />{ui.budget.abovePace}<b>{above}</b></span>
        <span><i className="dot red" />{ui.budget.overMany}<b className={over > 0 ? 'down' : ''}>{over}</b></span>
      </div>
      {worry.length === 0 ? (
        <div className="ov-bud-ok">{ui.budget.allOnTrack(items.length)}</div>
      ) : (
        <div className="bud-grid ov">
          {worry.map((s) => {
            const b = budgets.find((x) => x.id === s.budget_id)!
            return <BudgetRow key={s.budget_id} s={s} b={b} categories={categories} onOpen={open} compact />
          })}
        </div>
      )}
    </div>
  )
}
