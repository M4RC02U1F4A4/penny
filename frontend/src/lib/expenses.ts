import type { Category, CategoryRow } from '../api/types'

/** One slice of the period's expenses (issue #128): a top-level category
 * (null: uncategorised; "others": the smaller ones together). */
export interface ExpenseGroup {
  id: string | null
  category?: Category
  value: number
  /** What came back in refunds, already netted out of value (issue #113). */
  refunded: number
  prev: number
  /** Percent of the period's expenses. */
  share: number
  /** Percent change from the previous period; null when there was none. */
  change: number | null
  /** The top-level categories in the group: its own, or those of "others". */
  members: (string | null)[]
}

/** The percent change from prev to value, rounded; null without a prev. */
export function change(value: number, prev: number): number | null {
  return prev > 0 ? Math.round(((value - prev) / prev) * 100) : null
}

/** The net expenses of the top-level categories (refunds netted, the
 * uncategorised as a group), largest first: the first `max`, and the rest
 * together as "others" when there are more than one of them. */
export function expenseGroups(rows: CategoryRow[], prevRows: CategoryRow[], categories: Category[], max = 6): { groups: ExpenseGroup[]; total: number; count: number } {
  const spent = (rs: CategoryRow[], id: string | null) => {
    const r = rs.find((x) => x.parent_id === null && x.category_id === id)
    return r && r.net < 0 ? -r.net : 0
  }
  const tops = rows.filter((r) => r.parent_id === null && r.net < 0)
  const total = tops.reduce((s, r) => s + -r.net, 0)
  const all = tops
    .map((r) => {
      const value = -r.net
      const prev = spent(prevRows, r.category_id)
      return {
        id: r.category_id,
        category: categories.find((c) => c.id === r.category_id),
        value,
        refunded: r.in,
        prev,
        share: total ? (value / total) * 100 : 0,
        change: change(value, prev),
        members: [r.category_id],
      }
    })
    .sort((a, b) => b.value - a.value)
  if (all.length <= max + 1) return { groups: all, total, count: all.length }
  const rest = all.slice(max)
  const value = rest.reduce((s, g) => s + g.value, 0)
  const prev = rest.reduce((s, g) => s + g.prev, 0)
  const refunded = rest.reduce((s, g) => s + g.refunded, 0)
  const members = rest.map((g) => g.id)
  return { groups: [...all.slice(0, max), { id: 'others', value, refunded, prev, share: total ? (value / total) * 100 : 0, change: change(value, prev), members }], total, count: all.length }
}

/** What the members (top-level categories) spent, net of refunds, in each
 * month starting on the given dates (issue #184): from a categories report
 * by month; a month where they came out even or ahead counts 0. */
export function monthlySpent(rows: CategoryRow[], members: (string | null)[], starts: string[]): number[] {
  const tops = rows.filter((r) => r.parent_id === null && members.includes(r.category_id))
  return starts.map((start) =>
    tops.reduce((sum, r) => {
      const net = r.buckets.find((b) => b.start === start)?.net ?? 0
      return sum + (net < 0 ? -net : 0)
    }, 0),
  )
}
