import { describe, expect, it } from 'vitest'
import { formatBP, formatCents, formatMaybe, parseEuro } from './money'
import { addMonths, formatDayHeading, formatShortDay, relativeDay } from './dates'
import { csvAmount, toCSV } from './csv'

describe('money', () => {
  it('formats cents the Italian way', () => {
    expect(formatCents(-174235)).toBe('−1.742,35')
    expect(formatCents(286000, { sign: true })).toBe('+2.860,00')
    expect(formatCents(4424399, { currency: true })).toBe('44.243,99\u00a0€')
    expect(formatCents(5)).toBe('0,05')
    expect(formatCents(0, { sign: true })).toBe('0,00')
    expect(formatCents(100000000000000)).toBe('1.000.000.000.000,00')
    expect(formatMaybe(undefined, { currency: true })).toBe('—')
    expect(formatMaybe(0, { currency: true })).toBe('0,00\u00a0€')
  })
  it('reads what people type', () => {
    expect(parseEuro('1.234,5')).toBe(123450)
    expect(parseEuro('400,00 €')).toBe(40000)
    expect(parseEuro('12')).toBe(1200)
    expect(parseEuro('-3,20')).toBe(-320)
    expect(parseEuro('−11,99')).toBe(-1199)
    expect(parseEuro('12.50')).toBe(1250)
    expect(parseEuro('1.250')).toBe(125000)
    expect(parseEuro('12,345')).toBeNull()
    expect(parseEuro('abc')).toBeNull()
    expect(parseEuro('')).toBeNull()
  })
  it('reads a single dot with one or two digits as a decimal point', () => {
    expect(parseEuro('12.5')).toBe(1250)
    expect(parseEuro('0.5')).toBe(50)
    expect(parseEuro('-7.25')).toBe(-725)
    expect(parseEuro('1234.56')).toBe(123456)
    expect(parseEuro('1.234.567')).toBe(123456700)
    expect(parseEuro('1.234.5')).toBeNull()
    expect(parseEuro('12.')).toBeNull()
    expect(parseEuro('12.345.6')).toBeNull()
  })
  it('formats basis points', () => {
    expect(formatBP(476, { sign: true })).toBe('+4,8%')
    expect(formatBP(-1274)).toBe('−12,7%')
    expect(formatBP(null)).toBe('—')
  })
})

describe('dates', () => {
  it('names days without going through the zone', () => {
    expect(formatDayHeading('2026-11-28')).toBe('Sabato 28 novembre')
    expect(formatShortDay('2026-12-01')).toBe('mar 1 dic')
    expect(relativeDay('2026-11-30', '2026-11-30')).toBe('oggi')
    expect(relativeDay('2026-11-29', '2026-11-30')).toBe('ieri')
    expect(relativeDay('2025-11-27', '2026-11-30')).toBe('27 nov 2025')
  })
  it('clamps months', () => {
    expect(addMonths('2026-01-31', 1)).toBe('2026-02-28')
    expect(addMonths('2026-11-30', -12)).toBe('2025-11-30')
  })
})

describe('csv', () => {
  it('quotes and formats', () => {
    expect(toCSV([['a;b', 'c"d', 'e']])).toBe('"a;b";"c""d";e\r\n')
    expect(csvAmount(-174235)).toBe('-1742,35')
  })
  it('keeps names from becoming formulas, amounts stay numbers', () => {
    expect(toCSV([['=SUM(A1)', '+39 spesa', '-sconto', '@home', csvAmount(-500), '12,00']])).toBe("'=SUM(A1);'+39 spesa;'-sconto;'@home;-5,00;12,00\r\n")
    expect(toCSV([['=1;2']])).toBe(`"'=1;2"\r\n`)
    expect(toCSV([['Supermercato', '2026-11-30']])).toBe('Supermercato;2026-11-30\r\n')
  })
})

import { describeSchedule, scheduleDay } from './schedule'
import { shownVersion } from './version'

describe('version label', () => {
  it('shows a released version and hides the rest', () => {
    expect(shownVersion('0.88.0')).toBe('v0.88.0')
    expect(shownVersion('dev')).toBeNull()
    expect(shownVersion('')).toBeNull()
    expect(shownVersion(undefined)).toBeNull()
  })
})

describe('schedules', () => {
  it('reads like the drawing', () => {
    expect(describeSchedule({ every_n: 1, unit: 'month', anchor_date: '2026-01-27' })).toBe('ogni mese, il giorno 27')
    expect(describeSchedule({ every_n: 2, unit: 'month', anchor_date: '2026-01-28' })).toBe('ogni 2 mesi, il giorno 28')
    expect(describeSchedule({ every_n: 1, unit: 'year', anchor_date: '2026-03-12' })).toBe('ogni anno, il 12 marzo')
    expect(describeSchedule({ every_n: 2, unit: 'week', anchor_date: '2026-11-30' })).toBe('ogni 2 settimane, di lunedì')
    expect(describeSchedule({ every_n: 3, unit: 'day', anchor_date: '2026-11-30' })).toBe('ogni 3 giorni')
  })
  it('says where a weekend due date moves', () => {
    expect(describeSchedule({ every_n: 1, unit: 'month', anchor_date: '2027-01-02', weekend_shift: 'next_monday' })).toBe(
      'ogni mese, il giorno 2, nel fine settimana il lunedì dopo',
    )
    expect(describeSchedule({ every_n: 1, unit: 'week', anchor_date: '2027-01-02', weekend_shift: 'previous_friday' })).toBe(
      'ogni settimana, di sabato, nel fine settimana il venerdì prima',
    )
    expect(describeSchedule({ every_n: 1, unit: 'month', anchor_date: '2027-01-02', weekend_shift: 'none' })).toBe('ogni mese, il giorno 2')
    expect(describeSchedule({ every_n: 1, unit: 'day', anchor_date: '2027-01-02', weekend_shift: 'next_monday' })).toBe('ogni giorno')
  })
  it('gives a daily series no day of the period', () => {
    expect(scheduleDay({ unit: 'day', anchor_date: '2026-11-30' })).toBeNull()
    expect(scheduleDay({ unit: 'month', anchor_date: '2026-11-30' })).toBe('il giorno 30')
  })
})
