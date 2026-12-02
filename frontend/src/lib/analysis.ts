// Pure helpers of the movement analysis (issue #180): the views of
// Movimenti draw what these compute from the movements report.

type Day = { date: string; total: number }
type Cat = { category_id: string | null; total: number }

/** The running total of the days: the line of Confronta. */
export function cumulative(days: Day[]): number[] {
  let sum = 0
  return days.map((d) => (sum += d.total))
}

/** A straight line from zero to average over n days: the pace of the
 * average month. */
export function paceLine(average: number, n: number): number[] {
  return Array.from({ length: n }, (_, i) => Math.round((average * (i + 1)) / n))
}

/** Another period's total up to its day n, or its whole total when it has
 * fewer days. */
export function atSameDay(days: Day[], n: number): number {
  return days.slice(0, n).reduce((a, d) => a + d.total, 0)
}

export interface CategoryDelta {
  category_id: string | null
  now: number
  before: number
  diff: number
}

/** Every top category of either period, the biggest change first. */
export function categoryDeltas(now: Cat[], before: Cat[]): CategoryDelta[] {
  const rows = new Map<string | null, CategoryDelta>()
  const row = (id: string | null) => {
    let r = rows.get(id)
    if (!r) rows.set(id, (r = { category_id: id, now: 0, before: 0, diff: 0 }))
    return r
  }
  for (const c of now) row(c.category_id).now += c.total
  for (const c of before) row(c.category_id).before += c.total
  const out = [...rows.values()].map((r) => ({ ...r, diff: r.now - r.before }))
  return out.sort((a, b) => Math.abs(b.diff) - Math.abs(a.diff) || b.now - a.now)
}

/** The index of the highest positive value, -1 when there is none. */
export function highest(values: number[]): number {
  let at = -1
  values.forEach((v, i) => {
    if (v > 0 && (at < 0 || v > values[at]!)) at = i
  })
  return at
}

/** The blank cells before the first of a month in a calendar that starts
 * on Monday. */
export function mondayOffset(firstOfMonth: string): number {
  const [y, m, d] = firstOfMonth.split('-').map(Number)
  return (new Date(Date.UTC(y!, m! - 1, d!)).getUTCDay() + 6) % 7
}
