/** The cashback of an expense (issue #110) at bp basis points: rounded
 * down to the cent, as banks credit it and as the server keeps it. */
export function cashbackCents(amount: number, bp: number): number {
  return amount < 0 ? Math.floor((-amount * bp) / 10000) : 0
}

/** The cashback of an expense when it comes in on another day than the
 * expense (cashback_date, issue #186): what, when and where; null when it
 * comes in the same day, or there is none. */
export function lateCashback(t: {
  date: string
  amount: number
  cashback_bp: number | null
  cashback_account_id: string | null
  cashback_transaction_id: string | null
  cashback_date: string | null
}): { amount: number; date: string; accountId: string } | null {
  if (!t.cashback_bp || !t.cashback_account_id || !t.cashback_transaction_id || !t.cashback_date || t.cashback_date === t.date) return null
  const amount = cashbackCents(t.amount, t.cashback_bp)
  return amount > 0 ? { amount, date: t.cashback_date, accountId: t.cashback_account_id } : null
}

/** A list without the cashbacks that would stand on a day of their own:
 * one whose expense is not on the same day in the list shows under that
 * expense instead, with its date (lateCashback). */
export function foldLateCashbacks<T extends { id: string; date: string; cashback_of: string | null }>(items: T[]): T[] {
  return items.filter((t) => !t.cashback_of || items.some((o) => o.id === t.cashback_of && o.date === t.date))
}
