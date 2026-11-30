import type { Series } from '../api/types'
import { MONTHS, parse, weekday } from './dates'

const WEEKDAYS = ['domenica', 'lunedì', 'martedì', 'mercoledì', 'giovedì', 'venerdì', 'sabato']

/** "ogni mese, il giorno 27", "ogni 2 settimane, di lunedì", "ogni anno, il 12 marzo". */
export function describeSchedule(s: Pick<Series, 'every_n' | 'unit' | 'anchor_date'>): string {
  const n = s.every_n
  const { m, d } = parse(s.anchor_date)
  switch (s.unit) {
    case 'day':
      return n === 1 ? 'ogni giorno' : `ogni ${n} giorni`
    case 'week':
      return `${n === 1 ? 'ogni settimana' : `ogni ${n} settimane`}, di ${WEEKDAYS[weekday(s.anchor_date)]}`
    case 'year':
      return `${n === 1 ? 'ogni anno' : `ogni ${n} anni`}, il ${d} ${MONTHS[m - 1]}`
    default:
      return `${n === 1 ? 'ogni mese' : `ogni ${n} mesi`}, il giorno ${d}`
  }
}
