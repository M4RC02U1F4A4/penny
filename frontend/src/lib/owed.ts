// The shares others owe back of an expense (issue #200, canvas frame 69):
// you pay the dinner, the others give you their part later.
import type { OwedInput, OwedItem, OwedShare } from '../api/types'
import { daysBetween } from './dates'
import { parseEuro } from './money'

/** After this many days a share waiting is shown late, in amber. */
export const LATE_DAYS = 21

/** One person's share as typed in the expense's panel. */
export interface OwedDraft {
  person: string
  amount: string
}

/** The share of each of `people` when the expense is split in equal parts
 * with you too; the cent left over stays yours. */
export function equalShare(total: number, people: number): number {
  return people > 0 ? Math.floor(Math.abs(total) / (people + 1)) : 0
}

/** What the open shares still owe back. */
export function openOwed(shares: OwedShare[]): number {
  return shares.filter((s) => s.status === 'open').reduce((n, s) => n + s.amount, 0)
}

/** The typed rows as the API wants them; an empty row is left out, a row
 * with only a name or only an amount (or an amount that is not one) is in
 * `bad`. */
export function owedRows(rows: OwedDraft[]): { ok: true; items: OwedInput[] } | { ok: false; bad: number[] } {
  const items: OwedInput[] = []
  const bad: number[] = []
  rows.forEach((r, i) => {
    const person = r.person.trim()
    if (!person && !r.amount.trim()) return
    const cents = parseEuro(r.amount)
    if (!person || cents === null || cents <= 0) bad.push(i)
    else items.push({ person, amount: cents })
  })
  return bad.length ? { ok: false, bad } : { ok: true, items }
}

export interface PersonOwed {
  person: string
  total: number
  items: OwedItem[]
}

/** The open shares by person, in alphabetical order, each with its total. */
export function byPerson(items: OwedItem[]): PersonOwed[] {
  const map = new Map<string, PersonOwed>()
  for (const it of items) {
    const p = map.get(it.person) ?? { person: it.person, total: 0, items: [] }
    p.total += it.amount
    p.items.push(it)
    map.set(it.person, p)
  }
  return [...map.values()].sort((a, b) => a.person.localeCompare(b.person))
}

/** How many days a share has waited since its expense. */
export function waitingDays(date: string, today: string): number {
  return Math.max(0, daysBetween(date, today))
}

/** The open shares an income of `cents` on `date` may pay back: the same
 * amount, the expense nearest in time first. */
export function matchingShares(items: OwedItem[], cents: number, date: string): OwedItem[] {
  return items
    .filter((i) => i.amount === cents)
    .sort((a, b) => Math.abs(daysBetween(a.expense.date, date)) - Math.abs(daysBetween(b.expense.date, date)))
}

/** Saves a movement, then links it to a share it pays back (issue #219).
 * Once the movement exists the panel keeps it (`remember`): when the link
 * fails, saving again updates that movement and repeats the link, and
 * never creates a second one. */
export async function saveThenLink<T extends { id: string }>(
  existing: { id: string } | null,
  write: { create: () => Promise<T>; update: (id: string) => Promise<T> },
  link: ((saved: T) => Promise<T>) | null,
  remember: (saved: T) => void,
): Promise<T> {
  const saved = existing ? await write.update(existing.id) : await write.create()
  if (!existing) remember(saved)
  return link ? link(saved) : saved
}
