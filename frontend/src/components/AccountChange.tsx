import { useAccountChanges } from '../api/queries'
import type { Account } from '../api/types'
import { addDays, today } from '../lib/dates'
import { formatBP, formatCents } from '../lib/money'

/** Each account's change over the last 30 days, today included (issue #17). */
export function useLast30Days(): Map<string, number | null> | undefined {
  const now = today()
  return useAccountChanges(now, addDays(now, -29)).data
}

/** An account's balance with its 30-day change under it: green when up,
 * red when down, nothing when there is no base to compare with. */
export function BalanceWithChange({ a, bp }: { a: Account; bp: number | null | undefined }) {
  return (
    <span className="acc-v">
      <b className={`num ${a.balance < 0 ? 'down' : ''}`}>{formatCents(a.balance)}</b>
      {bp !== null && bp !== undefined && (
        <small className={`num ${bp > 0 ? 'up' : bp < 0 ? 'down' : 'muted'}`}>{formatBP(bp, { sign: true })}</small>
      )}
    </span>
  )
}
