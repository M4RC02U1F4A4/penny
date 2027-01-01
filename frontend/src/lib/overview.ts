import { periodRange, type PeriodValue } from '../components/period'
import { addMonths, endOfMonth } from './dates'

/** The dates the overview counts for a period (issue #279): the current one
 * only up to today, so a movement with a later date, as a late cashback,
 * counts from its day. Any other period is whole. */
export function rangeToToday(p: PeriodValue, today: string): { from: string; to: string } {
  const { from, to } = periodRange(p)
  return { from, to: from <= today && today < to ? today : to }
}

/** The six months the overview's small charts show (issue #184): those
 * ending with the period's month, or for a year with its last month, never
 * past today. */
export function lastSixMonths(p: PeriodValue, today: string): { from: string; to: string } {
  const current = today.slice(0, 7)
  let last = p.kind === 'month' ? p.value : `${p.value}-12`
  if (last > current) last = current
  return { from: addMonths(`${last}-01`, -5), to: last === current ? today : endOfMonth(`${last}-01`) }
}

/** The net worth split into cash-like accounts and investments, from each
 * account's value at the end of the period. */
export function splitNetWorth(accounts: { id: string; kind: string }[], values: { account_id: string; end: number }[]): { cash: number; investments: number } {
  let cash = 0
  let investments = 0
  for (const v of values) {
    const a = accounts.find((x) => x.id === v.account_id)
    if (!a) continue
    if (a.kind === 'investment') investments += v.end
    else cash += v.end
  }
  return { cash, investments }
}

/** Where a small line's points sit in a w×h box: spread across the width
 * (a single one on the right edge), the smallest value at the bottom and
 * the largest at the top; equal values on a flat line in the middle. */
export function sparkPoints(values: number[], w: number, h: number): [number, number][] {
  if (values.length === 0) return []
  const lo = Math.min(...values)
  const hi = Math.max(...values)
  const n = values.length
  return values.map((v, i) => [n === 1 ? w : (w * i) / (n - 1), hi === lo ? h / 2 : h - ((v - lo) / (hi - lo)) * h])
}
