import { useState, type FormEvent } from 'react'
import { Archive, ArchiveRestore, Lock, RotateCcw, Target, Trash2 } from 'lucide-react'
import { ApiError } from '../api/client'
import { useCategories, useWrite, writes } from '../api/queries'
import type { Budget, BudgetInput, BudgetStatus } from '../api/types'
import { CategoryInput, categoryLabel } from '../components/CategoryInput'
import { useConfirm } from '../components/Confirm'
import { Modal } from '../components/Modal'
import { fieldText, formErrorText, ui } from '../i18n'
import { nextPeriodStart, periodStartOf, withAmount, type Amount, type BudgetPeriod } from '../lib/budgets'
import { formatMonthYear, parse, shortMonth, today } from '../lib/dates'
import { BudgetHistoryChart, BudgetSuggestionBox } from './BudgetInsights'
import { formatCents, parseEuro } from '../lib/money'

const PERIODS: BudgetPeriod[] = ['month', 'quarter', 'year', 'custom']

/** "dicembre 2026", "ott–dic 2026", "2027": a period by its start. */
export function periodName(period: string, start: string): string {
  const { y, m } = parse(start)
  if (period === 'year') return String(y)
  if (period === 'quarter') return `${shortMonth(start)}–${shortMonth(`${y}-${String(m + 2).padStart(2, '0')}-01`)} ${y}`
  return formatMonthYear(start)
}

/** The amount in force for the period starting at from. */
const amountAt = (amounts: Amount[], from: string) =>
  amounts.filter((a) => a.from <= from).sort((a, b) => a.from.localeCompare(b.from)).pop()?.amount ?? 0

/** New budget, or the edit of one (frame 38 centre, frame 40 left): the
 * category and the period are fixed once created (issue #135). */
export function BudgetDialog({ budget, status, onClose }: { budget?: Budget; status?: BudgetStatus; onClose: () => void }) {
  const categories = useCategories().data ?? []
  const now = today()
  const [category, setCategory] = useState(budget?.category_id ?? '')
  const [period, setPeriod] = useState<BudgetPeriod>((budget?.period as BudgetPeriod) ?? 'month')
  const [start, setStart] = useState(now.slice(0, 7))
  const [from, setFrom] = useState(now)
  const [to, setTo] = useState('')
  const amounts: Amount[] = budget?.amounts ?? []
  const next = budget ? (budget.period === 'custom' ? budget.start : nextPeriodStart(budget.period as BudgetPeriod, now)) : ''
  const [amount, setAmount] = useState(budget ? formatCents(amountAt(amounts, next)) : '')
  const [carry, setCarry] = useState(budget?.carry ?? true)
  const [reset, setReset] = useState(false)
  const [error, setError] = useState<ApiError | null>(null)
  const save = useWrite((body: BudgetInput) => (budget ? writes.updateBudget({ id: budget.id, ...body }) : writes.createBudget(body)))
  const remove = useWrite(() => writes.deleteBudget(budget!.id))
  const ask = useConfirm()
  const fail = (x: unknown) => setError(x instanceof ApiError ? x : new ApiError(0, 'fallback', ''))
  const invalid = (field: string, code: string) => setError(new ApiError(422, 'validation_failed', '', [{ field, code }]))
  const ordinary = categories.filter((c) => !c.system_key)
  const name = categoryLabel(categories.find((c) => c.id === category), categories)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = parseEuro(amount)
    if (cents === null || cents < 0) return invalid('amounts', 'invalid')
    if (budget) {
      let list = budget.period === 'custom' ? [{ from: budget.start, amount: cents, reset_carry: false }] : amounts
      if (budget.period !== 'custom' && cents !== amountAt(amounts, next)) list = withAmount(list, next, cents)
      if (reset && status) list = withAmount(list, status.from, amountAt(list, status.from), true)
      save.mutate({ carry, amounts: list }, { onSuccess: onClose, onError: fail })
      return
    }
    if (!category) return invalid('category_id', 'required')
    const first = period === 'custom' ? from : periodStartOf(period, `${start}-01`)
    if (period === 'custom' && !to) return invalid('end', 'required')
    save.mutate(
      { category_id: category, period, start: first, end: period === 'custom' ? to : null, carry: period !== 'custom' && carry,
        amounts: [{ from: first, amount: cents, reset_carry: false }] },
      { onSuccess: onClose, onError: fail },
    )
  }
  const archive = (archived: boolean) => save.mutate({ archived }, { onSuccess: onClose, onError: fail })
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  const general = formErrorText(error, ['category_id', 'amounts', 'start', 'end'])
  const shownPeriod = budget ? (budget.period as BudgetPeriod) : period

  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={budget ? ui.budget.editTitle : ui.budget.newTitle}
        icon={<Target className="modal-ic" />}
        onClose={onClose}
        width={420}
        footer={
          <>
            {budget && (
              <>
                <button type="button" className="btn danger note-left"
                  onClick={async () =>
                    (await ask({ title: ui.budget.confirmDelete(name), body: ui.budget.confirmDeleteBody })) &&
                    remove.mutate(undefined, { onSuccess: onClose, onError: fail })
                  }>
                  <Trash2 />
                  {ui.actions.delete}
                </button>
                <button type="button" className="btn" onClick={async () =>
                  (budget.archived || (await ask({ title: ui.confirm.archiveBudget(name), body: ui.confirm.archiveBudgetBody, action: ui.budget.archive, icon: 'archive' }))) &&
                  archive(!budget.archived)
                }>
                  {budget.archived ? <ArchiveRestore /> : <Archive />}
                  {budget.archived ? ui.budget.reactivate : ui.budget.archive}
                </button>
              </>
            )}
            {!budget && (
              <button type="button" className="btn" onClick={onClose}>
                {ui.actions.cancel}
              </button>
            )}
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {budget ? ui.actions.save : ui.budget.create}
            </button>
          </>
        }
      >
        {general && <div className="form-error">{general}</div>}
        {budget && budget.period !== 'custom' && <BudgetHistoryChart id={budget.id} period={budget.period} />}
        {budget ? (
          <div className="row2">
            <div className="field">
              <span className="label">{ui.budget.category}</span>
              <div className="input ro">{name}<Lock /></div>
            </div>
            <div className="field">
              <span className="label">{ui.budget.period}</span>
              <div className="input ro">{ui.budget.periods[budget.period]![0]}<Lock /></div>
            </div>
          </div>
        ) : (
          <>
            <div className="field">
              <label htmlFor="b-cat">{ui.budget.category}</label>
              <CategoryInput id="b-cat" value={category} onChange={setCategory} categories={ordinary} required />
              {err('category_id') && <span className="field-error">{err('category_id')}</span>}
            </div>
            <div className="field">
              <span className="label">{ui.budget.period}</span>
              <div className="bud-periods">
                {PERIODS.map((p) => (
                  <button type="button" key={p} className="tile" aria-pressed={p === period} onClick={() => setPeriod(p)}>
                    <span>{ui.budget.periods[p]![0]}<small>{ui.budget.periods[p]![1]}</small></span>
                  </button>
                ))}
              </div>
            </div>
            {category && period !== 'custom' && <BudgetSuggestionBox category={category} period={period} onUse={(c) => setAmount(formatCents(c))} />}
          </>
        )}
        {budget ? (
          <div className="field">
            <label htmlFor="b-amount">{budget.period === 'custom' ? ui.budget.amountPer.custom : ui.budget.newAmount(periodName(budget.period, next))}</label>
            <input id="b-amount" className="input num" inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} autoFocus />
            {err('amounts') && <span className="field-error">{err('amounts')}</span>}
          </div>
        ) : (
          <div className="row2">
            <div className="field">
              <label htmlFor="b-amount">{ui.budget.amountPer[period]}</label>
              <input id="b-amount" className="input num" inputMode="decimal" placeholder="0,00" value={amount} onChange={(e) => setAmount(e.target.value)} />
              {err('amounts') && <span className="field-error">{err('amounts')}</span>}
            </div>
            {period === 'custom' ? (
              <div className="field">
                <label htmlFor="b-from">{ui.budget.fromPeriod.custom}</label>
                <input id="b-from" type="date" className="input" value={from} onChange={(e) => setFrom(e.target.value)} />
              </div>
            ) : (
              <div className="field">
                <label htmlFor="b-start">{ui.budget.fromPeriod[period]}</label>
                <input id="b-start" type="month" className="input" value={start} onChange={(e) => setStart(e.target.value)} />
                {err('start') && <span className="field-error">{err('start')}</span>}
              </div>
            )}
          </div>
        )}
        {!budget && period === 'custom' && (
          <div className="field">
            <label htmlFor="b-to">{ui.budget.to}</label>
            <input id="b-to" type="date" className="input" value={to} onChange={(e) => setTo(e.target.value)} />
            {err('end') && <span className="field-error">{err('end')}</span>}
          </div>
        )}
        {budget && budget.period !== 'custom' && amounts.length > 0 && (
          <div className="bud-hist">
            {withAmount(amounts, next, parseEuro(amount) ?? amountAt(amounts, next))
              .filter((a, i, all) => i === 0 || a.amount !== all[i - 1]!.amount || a.reset_carry)
              .map((a) => (
                <div key={a.from}>
                  <span>{ui.budget.since(periodName(budget.period, a.from))}</span>
                  <span className="num">{formatCents(a.amount)}</span>
                </div>
              ))}
          </div>
        )}
        {shownPeriod !== 'custom' && (
          <label className="toggle-row bud-carry">
            <input type="checkbox" role="switch" className="switch" checked={carry} onChange={(e) => setCarry(e.target.checked)} />
            <span>
              <b>{ui.budget.carry}</b>
              <small className="muted">{ui.budget.carryHint}</small>
            </span>
          </label>
        )}
        {budget && status && carry && status.carry_in !== 0 && status.status !== 'closed' && (
          <div className={`bud-carry-now ${status.carry_in < 0 ? 'neg' : ''}`}>
            <RotateCcw />
            <span>{reset ? ui.budget.carryReset : ui.budget.carryNow(periodName(budget.period, status.from), formatCents(status.carry_in, { sign: true }))}</span>
            {!reset && (
              <button type="button" className="btn" onClick={() => setReset(true)}>
                {ui.budget.resetCarry}
              </button>
            )}
          </div>
        )}
        {budget ? (
          <div className="faint small">{ui.budget.fixedHint}</div>
        ) : (
          <div className="note-box">{ui.budget.note(name || ui.budget.category.toLowerCase())}</div>
        )}
      </Modal>
    </form>
  )
}
