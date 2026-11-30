import type { Series } from '../api/types'
import { MONTHS, parse, weekday } from './dates'

const WEEKDAYS = ['domenica', 'lunedì', 'martedì', 'mercoledì', 'giovedì', 'venerdì', 'sabato']

type Schedule = Pick<Series, 'every_n' | 'unit' | 'anchor_date'>

/** Which day of the week, month or year a series falls on: "di lunedì",
 * "il giorno 27", "il 12 marzo"; null for a daily series, which has none. */
export function scheduleDay(s: Pick<Schedule, 'unit' | 'anchor_date'>): string | null {
  const { m, d } = parse(s.anchor_date)
  switch (s.unit) {
    case 'day':
      return null
    case 'week':
      return `di ${WEEKDAYS[weekday(s.anchor_date)]}`
    case 'year':
      return `il ${d} ${MONTHS[m - 1]}`
    default:
      return `il giorno ${d}`
  }
}

/** "ogni mese, il giorno 27", "ogni 2 settimane, di lunedì", "ogni anno, il 12 marzo", "ogni giorno". */
export function describeSchedule(s: Schedule): string {
  const n = s.every_n
  const every =
    s.unit === 'day'
      ? n === 1 ? 'ogni giorno' : `ogni ${n} giorni`
      : s.unit === 'week'
        ? n === 1 ? 'ogni settimana' : `ogni ${n} settimane`
        : s.unit === 'year'
          ? n === 1 ? 'ogni anno' : `ogni ${n} anni`
          : n === 1 ? 'ogni mese' : `ogni ${n} mesi`
  const day = scheduleDay(s)
  return day ? `${every}, ${day}` : every
}
