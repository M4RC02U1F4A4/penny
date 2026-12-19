import { ApiError } from '../api/client'
import { afterEach, describe, expect, it as test } from 'vitest'
import { formatBP, formatCents, parseEuro } from '../lib/money'
import { axisK } from '../pages/reports/NetWorthTab'
import { formatDayHeading, formatDayMonth } from '../lib/dates'
import { describeSchedule } from '../lib/schedule'
import { toCSV, csvAmount } from '../lib/csv'
import { LANGUAGES, dictionary, errorText, fieldText, resolveLanguage, setLanguage, systemCategoryName, type Dict } from './index'

/** Every key of a dictionary, as paths: "nav.overview", "dates.months". */
function keys(d: unknown, prefix = ''): string[] {
  if (d === null || typeof d !== 'object' || Array.isArray(d)) return [prefix]
  return Object.entries(d as Record<string, unknown>).flatMap(([k, v]) => keys(v, prefix ? `${prefix}.${k}` : k))
}

/** Every leaf: a non-empty string, a function that answers one, or a list
 * of them. */
function leaves(d: Dict): [string, unknown][] {
  const walk = (v: unknown, path: string): [string, unknown][] =>
    v !== null && typeof v === 'object' && !Array.isArray(v) ? Object.entries(v).flatMap(([k, x]) => walk(x, `${path}.${k}`)) : [[path, v]]
  return walk(d, '')
}

/** Arguments the Italian function at a path takes without throwing: all
 * text, or all numbers. */
function argsFor(path: string, arity: number): unknown[] {
  const fn = leaves(dictionary('it')).find(([p]) => p === path)![1] as (...a: unknown[]) => unknown
  for (const v of ['Casa', 2]) {
    const args = Array.from({ length: arity }, () => v)
    try {
      fn(...args)
      return args
    } catch {
      // try the next kind
    }
  }
  throw new Error(`no arguments for ${path}`)
}

afterEach(() => setLanguage('it'))

describe('dictionaries (issue #154)', () => {
  const it = dictionary('it')
  for (const { code } of LANGUAGES.filter((l) => l.code !== 'it')) {
    test(`${code} has exactly the Italian keys`, () => {
      expect(keys(dictionary(code)).sort()).toEqual(keys(it).sort())
    })
    test(`${code} has every word`, () => {
      const d = dictionary(code)
      expect(d).not.toBe(it)
      for (const [path, v] of leaves(d)) {
        if (typeof v === 'function') {
          expect(typeof v(...argsFor(path, v.length)), path).toBe('string')
        } else if (Array.isArray(v)) {
          for (const x of v) expect(String(x).length, path).toBeGreaterThan(0)
        } else if (typeof v === 'string') {
          expect(v.length, path).toBeGreaterThan(0)
        }
      }
      expect(d.dates.weekdays).toHaveLength(7)
      expect(d.dates.weekdaysShort).toHaveLength(7)
    })
  }
})

describe('formats follow the language', () => {
  test('Italian', () => {
    expect(formatCents(-123456, { currency: true })).toBe('−1.234,56 €')
    expect(parseEuro('1.234,5')).toBe(123450)
    expect(formatDayHeading('2026-11-28')).toBe('Sabato 28 novembre')
    expect(describeSchedule({ every_n: 2, unit: 'week', anchor_date: '2026-11-30' })).toBe('ogni 2 settimane, di lunedì')
  })
  test('English', () => {
    setLanguage('en')
    expect(formatCents(-123456, { currency: true })).toBe('−€1,234.56')
    expect(formatCents(123456)).toBe('1,234.56')
    expect(parseEuro('1,234.5')).toBe(123450)
    expect(parseEuro('12.50')).toBe(1250)
    expect(parseEuro('12,500')).toBe(1250000)
    expect(formatDayMonth('2026-11-27')).toBe('27 Nov')
    expect(toCSV([['Rent', csvAmount(-174235)]])).toBe('Rent,-1742.35\r\n')
  })
  test('French and German', () => {
    setLanguage('fr')
    expect(formatCents(123456)).toBe('1 234,56')
    expect(parseEuro('1 234,56')).toBe(123456)
    setLanguage('de')
    expect(formatCents(123456, { currency: true })).toBe('1.234,56 €')
    expect(formatDayMonth('2026-11-27')).toBe('27. Nov.')
  })
})

describe('resolveLanguage', () => {
  test('takes the saved one, else the browser, else Italian', () => {
    expect(resolveLanguage('de', ['en-US'])).toBe('de')
    expect(resolveLanguage(null, ['pt-BR', 'fr-CA', 'en'])).toBe('fr')
    expect(resolveLanguage(null, ['pt-BR'])).toBe('it')
    expect(resolveLanguage('xx', [])).toBe('it')
  })
})

describe('words by a server code (issue #217)', () => {
  test('only the dictionary’s own keys', () => {
    for (const code of ['constructor', 'toString', '__proto__', 'hasOwnProperty']) {
      expect(errorText(code)).toBe(errorText(undefined))
      expect(fieldText(code)).toBe(fieldText(undefined))
      expect(systemCategoryName(code)).toBeUndefined()
    }
    expect(errorText('not_found')).toBe(dictionary('it').errors.not_found)
    expect(systemCategoryName('cashback')).toBe('Cashback')
  })
})

describe('numbers without cents follow the language (issue #220)', () => {
  test('Italian', () => {
    expect(formatCents(1500000, { cents: 'ifAny' })).toBe('15.000')
    expect(formatCents(150050, { cents: 'ifAny' })).toBe('1.500,50')
    expect(formatCents(-129999, { sign: true, cents: 'none' })).toBe('−1.299')
    expect(formatCents(-50, { cents: 'none' })).toBe('−0')
    expect(formatCents(123400, { sign: true, cents: 'none' })).toBe('+1.234')
    expect(formatBP(500, { whole: true })).toBe('5%')
    expect(formatBP(476, { whole: true })).toBe('4,8%')
    expect(axisK(-125000)).toBe('−1,25k')
    expect(axisK(150000000)).toBe('1.500k')
  })
  test('English', () => {
    setLanguage('en')
    expect(formatCents(1500000, { cents: 'ifAny' })).toBe('15,000')
    expect(formatCents(150050, { cents: 'ifAny' })).toBe('1,500.50')
    expect(formatCents(-129999, { cents: 'none' })).toBe('−1,299')
    expect(formatCents(1250, { sign: true, currency: true })).toBe('+€12.50')
    expect(formatBP(500, { whole: true })).toBe('5%')
    expect(formatBP(476, { whole: true })).toBe('4.8%')
    expect(axisK(-125000)).toBe('−1.25k')
    expect(axisK(150000000)).toBe('1,500k')
  })
  test('German', () => {
    setLanguage('de')
    expect(formatCents(1500000, { cents: 'ifAny' })).toBe('15.000')
    expect(formatCents(-129999, { cents: 'none' })).toBe('−1.299')
    expect(formatCents(1250, { sign: true, currency: true })).toBe('+12,50\u00a0€')
    expect(formatBP(476, { whole: true })).toBe('4,8%')
    expect(axisK(50000)).toBe('0,5k')
  })
})

describe('a day heading outside the current year carries it (issue #240)', () => {
  test.each([
    ['it', 'Venerdì 28 novembre 2025'],
    ['en', 'Friday 28 November 2025'],
    ['fr', 'Vendredi 28 novembre 2025'],
    ['es', 'Viernes 28 de noviembre de 2025'],
    ['de', 'Freitag, 28. November 2025'],
  ] as const)('%s', (lang, heading) => {
    setLanguage(lang)
    expect(formatDayHeading('2025-11-28', 2026)).toBe(heading)
    expect(formatDayHeading('2025-11-28', 2025)).toBe(heading.replace(/( de)? 2025$/, ''))
  })
})

describe('errorText of any error', () => {
  test('an ApiError by its code, anything else by the general words', () => {
    expect(errorText(new ApiError(404, 'not_found', ''))).toBe(errorText('not_found'))
    expect(errorText(new Error('not_found'))).toBe(errorText(undefined))
    expect(errorText(null)).toBe(errorText(undefined))
  })
})
