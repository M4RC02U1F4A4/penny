// A spot check of a cash account against a bank statement (issue #157):
// the movements of a range as rows to tick. Nothing is saved.

import { addMonths, endOfMonth, startOfMonth } from './dates'

interface Movement {
  id: string
  date: string
  amount: number
  split_id?: string | null
  split?: { amount: number } | null
  draft?: boolean
}

export interface CheckRow<T extends Movement> {
  key: string
  date: string
  amount: number
  /** The movement the row stands for: a split's first part in the list. */
  tx: T
}

/** One row per line of the bank statement: a split is the whole payment
 * (the account moves once), a draft is none (it moves nothing, issue #166),
 * anything else is itself. Order is kept. */
export function checkRows<T extends Movement>(items: T[]): CheckRow<T>[] {
  const out: CheckRow<T>[] = []
  const seen = new Set<string>()
  for (const t of items) {
    if (t.draft) continue
    if (t.split_id) {
      if (seen.has(t.split_id)) continue
      seen.add(t.split_id)
      out.push({ key: `split:${t.split_id}`, date: t.date, amount: t.split?.amount ?? t.amount, tx: t })
      continue
    }
    out.push({ key: t.id, date: t.date, amount: t.amount, tx: t })
  }
  return out
}

/** How many rows are ticked and how many are left, with their sums. */
export function checkSummary(rows: { key: string; amount: number }[], ticked: Set<string>) {
  const sum = { ticked: { count: 0, total: 0 }, left: { count: 0, total: 0 } }
  for (const r of rows) {
    const s = ticked.has(r.key) ? sum.ticked : sum.left
    s.count++
    s.total += r.amount
  }
  return sum
}

/** The range a check starts on: the month before today's. */
export function lastMonth(today: string): { from: string; to: string } {
  const from = startOfMonth(addMonths(startOfMonth(today), -1))
  return { from, to: endOfMonth(from) }
}
