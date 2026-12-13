// What the event cards and page compute from the API's figures (issue #136).
import type { Transaction } from '../api/types'
import { ui } from '../i18n'
import { daysBetween, formatDayMonthLong, parse } from './dates'

/** "20 novembre", with the year when it is not this one's. */
function day(date: string, thisYear: number): string {
  return formatDayMonthLong(date, thisYear)
}

/** "3 – 10 luglio 2027 · tra 197 giorni", "dal 20 novembre · in corso". */
export function eventWhen(e: { start: string | null; end: string | null; state: string }, today: string): string {
  const year = parse(today).y
  let when: string
  if (e.start && e.end) {
    const s = parse(e.start)
    const t = parse(e.end)
    // The start carries no year when it shares the end's; within one month, only its day.
    const from = s.y === t.y && s.m === t.m ? String(s.d) : day(e.start, s.y === t.y ? s.y : year)
    when = `${from} – ${day(e.end, year)}`
  } else if (e.start) when = ui.events.since(day(e.start, year))
  else if (e.end) when = ui.events.until(day(e.end, year))
  else when = ui.events.noDates
  const state = e.state === 'upcoming' && e.start ? ui.events.inDays(daysBetween(today, e.start)) : ui.events.state[e.state]
  return `${when} · ${state}`
}

/** The parts of an event's bar, by category, in percent of its length:
 * the budget, or what was spent when that is more. */
export function eventSegments(
  e: { amount: number; spent: number; categories: { category_id: string | null; spent: number }[] },
  color: (categoryId: string | null) => string,
): { color: string; width: number }[] {
  const scale = Math.max(e.amount, e.spent)
  if (scale <= 0) return []
  return e.categories
    .filter((c) => c.spent > 0)
    .map((c) => ({ color: color(c.category_id), width: Math.round((c.spent / scale) * 1000) / 10 }))
}

/** Whether a movement of the list can be put in an event (issue #136): an
 * income or expense of a cash account, not a transfer, a split, a cashback
 * or a management cost. cashIds are the ids of the cash accounts. */
export function canGoInEvent(
  t: Pick<Transaction, 'transfer_id' | 'split_id' | 'cashback_of' | 'fee_cost_account_id' | 'account_id'>,
  cashIds: ReadonlySet<string>,
): boolean {
  return !t.transfer_id && !t.split_id && !t.cashback_of && !t.fee_cost_account_id && !!t.account_id && cashIds.has(t.account_id)
}
