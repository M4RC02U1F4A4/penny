import type { Series } from '../api/types'
import { ui } from '../i18n'
import { monthName, parse, weekday, weekdayName } from './dates'

type Schedule = Pick<Series, 'every_n' | 'unit' | 'anchor_date'> & Partial<Pick<Series, 'weekend_shift'>>

/** Which day of the week, month or year a series falls on: "di lunedì",
 * "il giorno 27", "il 12 marzo"; null for a daily series, which has none. */
export function scheduleDay(s: Pick<Schedule, 'unit' | 'anchor_date'>): string | null {
  const { m, d } = parse(s.anchor_date)
  switch (s.unit) {
    case 'day':
      return null
    case 'week':
      return ui.schedule.onWeekday(weekdayName(weekday(s.anchor_date)))
    case 'year':
      return ui.schedule.onDate(d, monthName(m))
    default:
      return ui.schedule.onDayOfMonth(d)
  }
}

/** "ogni mese, il giorno 27", "ogni 2 settimane, di lunedì", "ogni anno, il 12 marzo", "ogni giorno";
 * with a weekend shift "ogni mese, il giorno 2, nel fine settimana il lunedì dopo" (issue #231). */
export function describeSchedule(s: Schedule): string {
  const n = s.every_n
  const every =
    s.unit === 'day' ? ui.schedule.everyDay(n) : s.unit === 'week' ? ui.schedule.everyWeek(n) : s.unit === 'year' ? ui.schedule.everyYear(n) : ui.schedule.everyMonth(n)
  const day = scheduleDay(s)
  const text = day ? ui.schedule.join(every, day) : every
  const shift = s.unit !== 'day' && s.weekend_shift ? ui.schedule.weekend[s.weekend_shift] : undefined
  return shift ? ui.schedule.join(text, shift) : text
}
