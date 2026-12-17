// The arithmetic of the Anno tab (issue #235): what the page folds,
// pads and compares in what GET /reports/year sends.
import type { YearReview } from '../../api/types'
import { ui } from '../../i18n'
import { csvAmount, toCSV } from '../../lib/csv'
import { shortMonth } from '../../lib/dates'

export type YearCategory = YearReview['categories'][number]

/** The first n categories by what they took this year, and the rest folded
 * into one «Altre N» row (null when nothing is left over). */
export function topCategories(items: YearCategory[], n = 5) {
  const spent = items.filter((c) => c.spent > 0)
  const shown = spent.slice(0, n)
  const rest = spent.slice(n)
  const others = rest.length === 0 ? null : {
    count: rest.length,
    spent: rest.reduce((s, c) => s + c.spent, 0),
    previous: rest.reduce((s, c) => s + c.previous, 0),
  }
  return { shown, others }
}

/** Twelve months of the year, put_aside null for those not reached yet. */
export function monthBars(months: YearReview['months'], year: number) {
  return Array.from({ length: 12 }, (_, i) => {
    const start = `${year}-${String(i + 1).padStart(2, '0')}-01`
    const m = months.find((x) => x.start === start)
    return { start, put_aside: m ? m.summary.put_aside : null }
  })
}

/** The change from before to now in basis points; null without a before. */
export function changeBP(now: number, before: number): number | null {
  if (before === 0) return null
  return Math.round(((now - before) / Math.abs(before)) * 10000)
}

/** The months of the review as CSV, one row each. */
export function yearCSV(y: YearReview): string {
  return toCSV([
    ui.reports.year.csvHeader,
    ...y.months.map((m) => [
      shortMonth(m.start, true),
      csvAmount(m.summary.income),
      csvAmount(-m.summary.expenses),
      csvAmount(m.summary.put_aside),
      csvAmount(m.summary.invested),
      csvAmount(m.summary.left_over),
    ]),
  ])
}
