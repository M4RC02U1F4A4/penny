import { afterEach, describe, expect, it } from 'vitest'
import { setTimeZone, today } from './dates'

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
