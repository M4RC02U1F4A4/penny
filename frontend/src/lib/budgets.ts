// What the Budget page computes from the API's figures (issue #135): the
// server decided every amount, this only places them.
import { ui } from '../i18n'
import { addMonths, formatDayMonth, formatMonthYear, parse, shortMonth } from './dates'

export type BudgetPeriod = 'month' | 'quarter' | 'year' | 'custom'

export interface Amount {
  from: string
  amount: number
  reset_carry?: boolean
}

/** The first day of the repeating period that contains a day. */
export function periodStartOf(period: BudgetPeriod, date: string): string {
  const { y, m } = parse(date)
  const pad = (n: number) => String(n).padStart(2, '0')
  if (period === 'year') return `${y}-01-01`
  if (period === 'quarter') return `${y}-${pad(Math.floor((m - 1) / 3) * 3 + 1)}-01`
  return `${y}-${pad(m)}-01`
}

/** The first day of the period after the one that contains a day. */
export function nextPeriodStart(period: BudgetPeriod, date: string): string {
  const months = period === 'year' ? 12 : period === 'quarter' ? 3 : 1
  return addMonths(periodStartOf(period, date), months)
}

/** The tag of a row: "mensile", "trimestrale · ott–dic", "annuale", or the
 * dates of a custom budget, in the interface's language. */
export function periodTag(period: BudgetPeriod, from: string, to: string): string {
  const word = (p: BudgetPeriod) => ui.budget.periods[p]![0].toLowerCase()
  switch (period) {
    case 'month':
    case 'year':
      return word(period)
    case 'quarter':
      return `${word(period)} · ${shortMonth(from)}–${shortMonth(to)}`
    default:
      return `${formatDayMonth(from)} – ${formatDayMonth(to)}`
  }
}

/** The history with an amount from a period on: it replaces the entry of
 * that period, if there is one. */
export function withAmount(amounts: Amount[], from: string, amount: number, resetCarry = false): Amount[] {
  const kept = amounts.filter((a) => a.from !== from)
  return [...kept, { from, amount, reset_carry: resetCarry }].sort((a, b) => a.from.localeCompare(b.from))
}

/** The bar of a row, in percent of its length: the spent part, where the
 * available ends when overspent (beyond it the bar is hatched), the
 * upcoming payments after the spent part, and today's mark. */
export function budgetBar(s: { available: number; spent: number; upcoming: number; elapsed_bp: number | null }) {
  const today = s.elapsed_bp === null ? null : Math.round(s.elapsed_bp / 100)
  if (s.available < 0 && s.spent <= 0) return { fill: 100, overFrom: 0, soon: 0, today }
  if (s.spent > s.available && s.spent > 0) {
    return { fill: 100, overFrom: Math.max(0, Math.round((s.available / s.spent) * 100)), soon: 0, today }
  }
  const pct = (v: number) => (s.available > 0 ? Math.round((Math.max(0, v) / s.available) * 100) : 0)
  const fill = pct(s.spent)
  return { fill, overFrom: null, soon: Math.min(pct(s.upcoming), 100 - fill), today }
}

/** The budgets a month does not show that the page still lists below its
 * rows (final review, findings 2 and 3): those that start after today,
 * soonest first, and the archived ones, so both can be edited, reactivated
 * or deleted. A custom budget that has ended shows in its own months. */
export function otherBudgets<B extends { id: string; start: string; archived: boolean }>(budgets: B[], shown: Set<string>, today: string) {
  const rest = budgets.filter((b) => !shown.has(b.id))
  return {
    upcoming: rest.filter((b) => !b.archived && b.start > today).sort((a, b) => a.start.localeCompare(b.start)),
    archived: rest.filter((b) => b.archived),
  }
}

/** The budgets the overview shows (issue #137): over first, then above
 * their pace. */
export function needsAttention<S extends { status: string; left: number }>(items: S[]): S[] {
  const over = items.filter((s) => s.left < 0)
  const above = items.filter((s) => s.left >= 0 && s.status === 'above_pace')
  return [...over, ...above]
}

/** The payment a budget row names as the next one: the first due today or
 * later, or, when every one left is past due, the earliest of them. The
 * server sends them in date order (issue #144). */
export function nextDue<D extends { date: string }>(due: D[], today: string): D | undefined {
  return due.find((x) => x.date >= today) ?? due[0]
}

/** How many budgets go when a category is deleted: its own and those of its
 * subcategories, archived ones included (issue #143). */
export function budgetsDeletedWith(
  categoryId: string,
  budgets: { category_id: string }[],
  categories: { id: string; parent_id: string | null }[],
): number {
  const gone = new Set([categoryId, ...categories.filter((c) => c.parent_id === categoryId).map((c) => c.id)])
  return budgets.filter((b) => gone.has(b.category_id)).length
}

/** What a budget row opens in Movimenti (issue #142): a month or a year is
 * the period shared with Panoramica, a quarter or custom dates a range of
 * their own. from and to are the row's period. */
export function movementsOf(
  period: BudgetPeriod,
  from: string,
  to: string,
): { period: { kind: 'month' | 'year'; value: string } } | { from: string; to: string } {
  if (period === 'month') return { period: { kind: 'month', value: from.slice(0, 7) } }
  if (period === 'year') return { period: { kind: 'year', value: from.slice(0, 4) } }
  return { from, to }
}

/** How many periods the small chart of a budget card shows (D3, issue
 * #171): six months, four quarters, two years; none for custom dates. */
export function sparkPeriods(period: string): number {
  return period === 'month' ? 6 : period === 'quarter' ? 4 : period === 'year' ? 2 : 0
}

/** "dicembre 2026", "ott–dic 2026", "2027": a period by its start. */
export function periodName(period: string, start: string): string {
  const { y, m } = parse(start)
  if (period === 'year') return String(y)
  if (period === 'quarter') return `${shortMonth(start)}–${shortMonth(`${y}-${String(m + 2).padStart(2, '0')}-01`)} ${y}`
  return formatMonthYear(start)
}

/** A period in short, as under its bar or on the carry tag: "nov",
 * "ott–dic", "2026"; custom dates by their months. */
export function periodShort(period: string, from: string, to: string): string {
  if (period === 'year') return String(parse(from).y)
  if (period === 'month') return shortMonth(from)
  return `${shortMonth(from)}–${shortMonth(to)}`
}

/** The period before the one starting on from, as the carry tag names it:
 * "nov", "lug–set", "2025"; null for custom dates. */
export function carrySource(period: string, from: string): string | null {
  const months = period === 'month' ? 1 : period === 'quarter' ? 3 : period === 'year' ? 12 : 0
  if (months === 0) return null
  return periodShort(period, addMonths(from, -months), addMonths(from, -1))
}
