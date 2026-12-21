// Dates are YYYY-MM-DD strings with no time and no zone, as the API sends
// them. Nothing here goes through new Date("YYYY-MM-DD"), which reads UTC
// and shows the day before in western zones.

import { language, ui } from '../i18n'

// Names in the language of the interface (issue #154): read at each call,
// so they follow a change of language.
/** "novembre", for a month 1–12. */
export const monthName = (m: number) => ui.dates.months[m - 1]!
const monthShort = (m: number) => ui.dates.monthsShort[m - 1]!
/** "lunedì", for a weekday 0 (Sunday)–6. */
export const weekdayName = (w: number) => ui.dates.weekdays[w]!

export interface YMD {
  y: number
  m: number // 1–12
  d: number
}

export function parse(date: string): YMD {
  const [y, m, d] = date.split('-').map(Number)
  return { y: y!, m: m!, d: d! }
}

export function iso({ y, m, d }: YMD): string {
  return `${String(y).padStart(4, '0')}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`
}

function utc(date: string): Date {
  const { y, m, d } = parse(date)
  return new Date(Date.UTC(y, m - 1, d))
}

function fromUTC(t: Date): string {
  return iso({ y: t.getUTCFullYear(), m: t.getUTCMonth() + 1, d: t.getUTCDate() })
}

export function weekday(date: string): number {
  return utc(date).getUTCDay()
}

export function addDays(date: string, n: number): string {
  const t = utc(date)
  t.setUTCDate(t.getUTCDate() + n)
  return fromUTC(t)
}

export function daysBetween(a: string, b: string): number {
  return Math.round((utc(b).getTime() - utc(a).getTime()) / 86400000)
}

export function daysInMonth(y: number, m: number): number {
  return new Date(Date.UTC(y, m, 0)).getUTCDate()
}

export function startOfMonth(date: string): string {
  const { y, m } = parse(date)
  return iso({ y, m, d: 1 })
}

export function endOfMonth(date: string): string {
  const { y, m } = parse(date)
  return iso({ y, m, d: daysInMonth(y, m) })
}

export function addMonths(date: string, n: number): string {
  const { y, m, d } = parse(date)
  const total = y * 12 + (m - 1) + n
  const ny = Math.floor(total / 12)
  const nm = (total % 12) + 1
  return iso({ y: ny, m: nm, d: Math.min(d, daysInMonth(ny, nm)) })
}

/** Today in the browser's zone, as a date. */
// The zone the server counts days in (GET /auth/config): the app's today
// is the server's, not the browser's, so both agree around midnight.
let serverZone: string | undefined

export function setTimeZone(zone: string | undefined) {
  serverZone = zone
}

export function today(now: Date = new Date()): string {
  if (serverZone) {
    try {
      const parts = new Intl.DateTimeFormat('en-CA', { timeZone: serverZone, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(now)
      const get = (t: string) => Number(parts.find((p) => p.type === t)?.value)
      return iso({ y: get('year'), m: get('month'), d: get('day') })
    } catch {
      // an unknown zone: the browser's day
    }
  }
  return iso({ y: now.getFullYear(), m: now.getMonth() + 1, d: now.getDate() })
}

export const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/** A word of the interface inside a phrase: small, except in German, whose
 * nouns keep their capital (issue #267). */
export const inText = (s: string) => (language === 'de' ? s : s.toLowerCase())

/** "sabato 29 novembre", as the language writes it inside a phrase. */
export function dayInText(date: string): string {
  const { m, d } = parse(date)
  return ui.dates.dayHeading(weekdayName(weekday(date)), d, monthName(m), undefined)
}

/** "Sabato 29 novembre", or "Sabato 29 novembre 2025" outside the given year. */
export function formatDayHeading(date: string, currentYear?: number): string {
  const { y, m, d } = parse(date)
  return cap(ui.dates.dayHeading(weekdayName(weekday(date)), d, monthName(m), currentYear !== undefined && y !== currentYear ? y : undefined))
}

/** "lun 1 dic" */
export function formatShortDay(date: string): string {
  const { m, d } = parse(date)
  return ui.dates.shortDay(ui.dates.weekdaysShort[weekday(date)]!, d, monthShort(m))
}

/** "27 nov", or "27 nov 2025" outside the given year. */
export function formatDayMonth(date: string, currentYear?: number): string {
  const { y, m, d } = parse(date)
  return currentYear !== undefined && y !== currentYear ? ui.dates.dayMonthYear(d, monthShort(m), y) : ui.dates.dayMonth(d, monthShort(m))
}

/** "27 novembre", or "27 novembre 2025" outside the given year. */
export function formatDayMonthLong(date: string, currentYear?: number): string {
  const { y, m, d } = parse(date)
  return currentYear !== undefined && y !== currentYear ? ui.dates.long(d, monthName(m), y) : ui.dates.dayMonthLong(d, monthName(m))
}

/** "27 novembre 2026" */
export function formatLong(date: string): string {
  const { y, m, d } = parse(date)
  return ui.dates.long(d, monthName(m), y)
}

/** "novembre 2026" for a month (YYYY-MM or a date in it). */
export function formatMonthYear(date: string): string {
  const { y, m } = parse(date.length === 7 ? `${date}-01` : date)
  return ui.dates.monthYear(monthName(m), y)
}

/** "nov 2026" / "mar" for chart axes. */
export function shortMonth(date: string, withYear = false): string {
  const { y, m } = parse(date)
  return withYear ? ui.dates.shortMonthYear(monthShort(m), y) : monthShort(m)
}

/** "oggi", "ieri", or "27 nov". */
export function relativeDay(date: string, todayDate: string): string {
  const diff = daysBetween(date, todayDate)
  if (diff === 0) return ui.time.today
  if (diff === 1) return ui.time.yesterday
  return formatDayMonth(date, parse(todayDate).y)
}
