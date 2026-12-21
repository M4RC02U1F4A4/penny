import { afterEach, describe, expect, it } from 'vitest'
import { setLanguage } from '../i18n'
import { dayInText, inText, setTimeZone, today } from './dates'

describe('today', () => {
  afterEach(() => setTimeZone(undefined))
  it('counts the day in the server’s time zone', () => {
    // 23:30 UTC on 30 November is already 1 December in Rome.
    const late = new Date('2026-11-30T23:30:00Z')
    setTimeZone('Europe/Rome')
    expect(today(late)).toBe('2026-12-01')
    setTimeZone('UTC')
    expect(today(late)).toBe('2026-11-30')
  })
  it('falls back to the browser’s day for an unknown zone', () => {
    setTimeZone('Nowhere/Invented')
    const now = new Date(2026, 10, 30, 12)
    expect(today(now)).toBe('2026-11-30')
  })
})

describe('words inside a phrase (issue #267)', () => {
  afterEach(() => setLanguage('it'))
  it.each([['it', 'lunedì 21 dicembre'], ['en', 'Monday 21 December'], ['de', 'Montag, 21. Dezember']] as const)('writes a day as %s does', (lang, want) => {
    setLanguage(lang)
    expect(dayInText('2026-12-21')).toBe(want)
  })
  it('keeps the capital of German nouns only', () => {
    expect(inText('Conto corrente')).toBe('conto corrente')
    setLanguage('de')
    expect(inText('Girokonto')).toBe('Girokonto')
  })
})
