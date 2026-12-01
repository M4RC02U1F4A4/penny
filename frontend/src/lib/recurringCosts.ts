// What recurring series cost over a year (frame 44, issue #139), from
// GET /recurring/costs: the server counted the due dates, this adds up.

export interface SeriesCost {
  series_id: string
  occurrences: number
  total: number
}

interface SeriesLike {
  id: string
  kind: string
  amount: number
  category_id: string | null
  to_account_id: string | null
}

/** Expenses as positive amounts; income, and transfers into investments,
 * beside them; expenses by top category and the five dearest series, both
 * biggest first. monthly is the year's twelfth. */
export function recurringSummary(
  series: SeriesLike[],
  costs: SeriesCost[],
  topCategory: (id: string | null) => string | null,
  isInvestment: (accountId: string | null) => boolean,
) {
  const byId = new Map(series.map((s) => [s.id, s]))
  let expenses = 0
  let income = 0
  let invested = 0
  let count = 0
  const cats = new Map<string | null, number>()
  const dearest: { seriesId: string; yearly: number; monthly: number }[] = []
  for (const c of costs) {
    const s = byId.get(c.series_id)
    if (!s) continue
    if (s.kind === 'transfer') {
      if (isInvestment(s.to_account_id)) invested += c.total
      continue
    }
    if (c.total > 0) {
      income += c.total
      continue
    }
    const yearly = -c.total
    expenses += yearly
    count++
    const top = topCategory(s.category_id)
    cats.set(top, (cats.get(top) ?? 0) + yearly)
    dearest.push({ seriesId: s.id, yearly, monthly: Math.round(yearly / 12) })
  }
  return {
    expenses,
    monthly: Math.round(expenses / 12),
    count,
    income,
    invested,
    byCategory: [...cats.entries()].map(([categoryId, total]) => ({ categoryId, total })).sort((a, b) => b.total - a.total),
    dearest: dearest.sort((a, b) => b.yearly - a.yearly).slice(0, 5),
  }
}
