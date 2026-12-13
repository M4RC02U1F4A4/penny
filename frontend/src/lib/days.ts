// Lists of movements by day (issue #216): Movimenti, the account page,
// Ultimi movimenti and the spot check group and total a day the same way.

import type { Transaction } from '../api/types'

/** What a day needs to know of a movement to total it. */
interface Dated {
  date: string
  amount: number
  draft?: boolean | null
  transfer_id?: string | null
  leg?: string | null
}

export interface Day<T> {
  date: string
  items: T[]
  /** The money that left or entered the accounts that day. */
  total: number
}

/** Movements that come newest first, grouped by day, each day with the
 * money that left or entered the accounts. A draft moves nothing (issue
 * #166); a split counts once, as the sum of its parts; a transfer's fee
 * leaves the accounts; a transfer itself moves money only when the list is
 * one account's (`transfersMove`), otherwise it moves it between them. */
export function groupDays<T extends Dated>(items: T[], transfersMove: boolean): Day<T>[] {
  const out: Day<T>[] = []
  for (const t of items) {
    let d = out[out.length - 1]
    if (!d || d.date !== t.date) {
      d = { date: t.date, items: [], total: 0 }
      out.push(d)
    }
    d.items.push(t)
    if (!t.draft && (!t.transfer_id || transfersMove || t.leg === 'fee')) d.total += t.amount
  }
  return out
}

/** A row of a transaction list: a fee leg comes right after its transfer's
 * row, and a cashback right after its expense (issue #110), nested under
 * it, when that row is in the same list. */
export interface ListRow {
  t: Transaction
  nested: boolean
  /** The row that stands for a whole split (issue #140), its parts nested
   * under it. */
  splitHead?: boolean
  /** On a split's head, the parts in the list and their sum: a filter can
   * leave some out (issue #147). */
  shown?: { count: number; amount: number }
}

/** The rows of a list. Movimenti heads a split with a row of its own and
 * nests its parts under it (`heads`); every other list shows the parts as
 * ordinary rows, so the payment is drawn and counted once (issue #216). */
export function withFeesUnderTransfers(items: Transaction[], heads = true): ListRow[] {
  const fees = items.filter((t) => t.leg === 'fee' && items.some((o) => o.transfer_id === t.transfer_id && o.leg !== 'fee'))
  const cashbacks = items.filter((t) => t.cashback_of && items.some((o) => o.id === t.cashback_of))
  const out: ListRow[] = []
  const headed = new Set<string>()
  for (const t of items) {
    if (fees.includes(t) || cashbacks.includes(t)) continue
    if (t.split_id) {
      if (headed.has(t.split_id)) continue
      headed.add(t.split_id)
      // The parts in the order they were entered, not newest first.
      const order = t.split?.part_ids ?? []
      const parts = items.filter((p) => p.split_id === t.split_id)
      if (heads) out.push({ t, nested: false, splitHead: true, shown: { count: parts.length, amount: parts.reduce((n, p) => n + p.amount, 0) } })
      parts.sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id))
      for (const p of parts) out.push({ t: p, nested: heads })
      continue
    }
    out.push({ t, nested: false })
    for (const c of cashbacks) if (c.cashback_of === t.id) out.push({ t: c, nested: true })
    const next = items[items.indexOf(t) + 1]
    const lastOfTransfer = t.transfer_id && t.leg !== 'fee' && !(next && next.transfer_id === t.transfer_id && next.leg !== 'fee')
    if (lastOfTransfer) for (const f of fees) if (f.transfer_id === t.transfer_id) out.push({ t: f, nested: true })
  }
  return out
}
