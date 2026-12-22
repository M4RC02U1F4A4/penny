// The arithmetic of the Anni tab (issue #272): what the page folds, rounds
// and compares in what GET /reports/years sends.
import type { YearsReview } from '../../api/types'
import { ui } from '../../i18n'
import { csvAmount, toCSV } from '../../lib/csv'

export type YearsCategory = YearsReview['categories'][number]
export type YearColumn = YearsReview['years'][number]

/** How many years the page shows: a number of them, or the whole history. */
export type YearsChoice = '3' | '5' | '10' | 'all'

/** The choices a history leaves: the numbers of years shorter than it, and
 * the whole of it. */
export function yearsChoices(first: string | undefined, now: string): YearsChoice[] {
  const history = Number(now.slice(0, 4)) - Number((first ?? now).slice(0, 4)) + 1
  return [...(['3', '5', '10'] as const).filter((n) => Number(n) < history), 'all']
}

/** The years to ask for, no more than the 50 the server answers. */
export function yearsWindow(choice: YearsChoice, first: string | undefined, now: string): { from: number; to: number } {
  const to = Number(now.slice(0, 4))
  const from = choice === 'all' ? Number((first ?? now).slice(0, 4)) : to - Number(choice) + 1
  return { from: Math.min(to, Math.max(from, to - 49)), to }
}

const KEY = 'penny-years'

/** The choice remembered in this browser; 5 years the first time. */
export function loadYearsChoice(): YearsChoice {
  try {
    const v = localStorage.getItem(KEY)
    if (v === '3' || v === '5' || v === '10' || v === 'all') return v
  } catch {
    // no storage: the default
  }
  return '5'
}

export function saveYearsChoice(v: YearsChoice): void {
  try {
    localStorage.setItem(KEY, v)
  } catch {
    // not remembered, still applied
  }
}

/** The first n categories and the others folded into one; a single one left
 * over is shown as itself. */
export function foldYears(items: YearsCategory[], n: number) {
  if (items.length <= n + 1) return { shown: items, others: null }
  const rest = items.slice(n)
  return {
    shown: items.slice(0, n),
    others: {
      count: rest.length,
      spent: rest[0]!.spent.map((_, i) => rest.reduce((s, c) => s + c.spent[i]!, 0)),
      total: rest.reduce((s, c) => s + c.total, 0),
    },
  }
}

/** How dark each year of a row is, 0 to 1, between its smallest and its
 * largest amount; the same amount every year is no darker in any. */
export function rowHeat(spent: number[]): number[] {
  const lo = Math.min(...spent)
  const hi = Math.max(...spent)
  return spent.map((v) => (v <= 0 || hi === lo ? 0 : (v - lo) / (hi - lo)))
}

/** Rounds parts of a whole so that they still make it up: the largest
 * remainders are rounded up. */
export function roundTo(parts: number[], whole: number): number[] {
  const out = parts.map(Math.floor)
  let left = whole - out.reduce((s, v) => s + v, 0)
  const order = parts.map((v, i) => ({ i, r: v - Math.floor(v) })).sort((a, b) => b.r - a.r)
  for (const { i } of order) {
    if (left <= 0) break
    out[i]!++
    left--
  }
  return out
}

/** Where every 100 € that came in went in a year: the categories shown, the
 * other expenses and what was put aside, making 100. When more was spent
 * than came in they make more than 100, by `over`. Null without income. */
export function hundred(y: YearColumn, shown: number[]): { parts: number[]; others: number; putAside: number; over: number } | null {
  const { income, expenses, put_aside } = y.summary
  if (income <= 0) return null
  const others = Math.max(0, expenses - shown.reduce((s, v) => s + v, 0))
  const all = [...shown, others, Math.max(0, put_aside)].map((v) => (v / income) * 100)
  const over = put_aside < 0 ? Math.round((-put_aside / income) * 100) : 0
  const r = roundTo(all, 100 + over)
  return { parts: r.slice(0, shown.length), others: r[shown.length]!, putAside: r[shown.length + 1]!, over }
}

export type WorthKey = 'start' | 'putAside' | 'opening' | 'gain' | 'fees'

/** What today's net worth is made of: the parts that raise it, drawn, and
 * those that lower it, listed. Together they are the net worth. */
export function worthParts(y: YearsReview): { up: { key: WorthKey; value: number }[]; down: { key: WorthKey; value: number }[] } {
  const n = y.net_worth
  const parts: { key: WorthKey; value: number }[] = [
    { key: 'start', value: n.start },
    { key: 'opening', value: n.opening },
    { key: 'putAside', value: y.summary.put_aside },
    { key: 'gain', value: n.gain },
    { key: 'fees', value: -n.fees },
  ]
  return { up: parts.filter((p) => p.value > 0), down: parts.filter((p) => p.value < 0) }
}

/** The amounts of the two years compared, null when there are not two. */
export function compared<T>(y: YearsReview, of: (c: YearColumn, i: number) => T): { from: T; to: T } | null {
  if (!y.compare) return null
  const at = (year: number) => y.years.findIndex((c) => c.year === year)
  const [a, b] = [at(y.compare.from), at(y.compare.to)]
  return { from: of(y.years[a]!, a), to: of(y.years[b]!, b) }
}

/** One row per year. */
export function yearsCSV(y: YearsReview): string {
  return toCSV([
    ui.reports.years.csvHeader,
    ...y.years.map((c) => [
      String(c.year),
      csvAmount(c.summary.income),
      csvAmount(-c.summary.expenses),
      csvAmount(c.summary.put_aside),
      csvAmount(c.summary.invested),
      csvAmount(c.summary.left_over),
      csvAmount(c.net_worth),
      c.investments ? csvAmount(c.investments.gain) : '',
    ]),
  ])
}
