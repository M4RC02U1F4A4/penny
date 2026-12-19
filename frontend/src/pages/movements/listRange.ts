import { periodRange, type PeriodValue } from '../../components/period'

/** The dates Movimenti's list asks for: the whole history of an account
 * or merchant opened from its page (whole); else a budget's own dates
 * (own), a filter that a search keeps; else, while searching, the whole
 * history (issue #240); else the chosen period. */
export function listRange({ period, search, own, whole }: { period: PeriodValue; search: string; own?: { from: string; to: string } | null; whole?: boolean }): { from?: string; to?: string } {
  if (whole) return {}
  if (own) return own
  if (search.trim() !== '') return {}
  return periodRange(period)
}
