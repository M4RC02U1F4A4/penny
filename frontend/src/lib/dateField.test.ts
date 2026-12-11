import { describe, expect, it } from 'vitest'
import { dayFirst, readDate, typeDate } from './dateField'

describe('dayFirst (issue #206)', () => {
  it('writes a date day first with the separator of the language', () => {
    expect(dayFirst('2026-11-30', '/')).toBe('30/11/2026')
    expect(dayFirst('2026-01-05', '.')).toBe('05.01.2026')
  })
  it('leaves no date empty', () => {
    expect(dayFirst('', '/')).toBe('')
  })
})

describe('readDate (issue #206)', () => {
  it('reads day, month and year with any usual separator', () => {
    expect(readDate('30/11/2026')).toBe('2026-11-30')
    expect(readDate('30.11.2026')).toBe('2026-11-30')
    expect(readDate('30-11-2026')).toBe('2026-11-30')
    expect(readDate(' 5/1/2026 ')).toBe('2026-01-05')
  })
  it('takes a two-digit year as this century', () => {
    expect(readDate('05/01/27')).toBe('2027-01-05')
  })
  it('takes eight digits in a row', () => {
    expect(readDate('15012027')).toBe('2027-01-15')
  })
  it('refuses a day that does not exist, and anything incomplete', () => {
    expect(readDate('31/02/2027')).toBeNull()
    expect(readDate('29/02/2027')).toBeNull()
    expect(readDate('29/02/2028')).toBe('2028-02-29')
    expect(readDate('00/01/2027')).toBeNull()
    expect(readDate('15/13/2027')).toBeNull()
    expect(readDate('15/01/')).toBeNull()
    expect(readDate('domani')).toBeNull()
  })
})

describe('typeDate (issue #206)', () => {
  it('puts the separators in as the digits come', () => {
    let text = ''
    for (const ch of '15012027') text = typeDate(text, text + ch, '/')
    expect(text).toBe('15/01/2027')
  })
  it('writes a typed separator as the language does', () => {
    expect(typeDate('15', '15.', '/')).toBe('15/')
    expect(typeDate('15', '15/', '.')).toBe('15.')
  })
  it('takes no second separator when the person types the one that came by itself', () => {
    expect(typeDate('15/', '15//', '/')).toBe('15/')
    expect(typeDate('15/01/', '15/01/.', '/')).toBe('15/01/')
  })
  it('does not stand in the way of deleting', () => {
    expect(typeDate('15/01/', '15/01', '/')).toBe('15/01')
    expect(typeDate('15/', '15', '/')).toBe('15')
  })
  it('lays out eight pasted digits', () => {
    expect(typeDate('', '15012027', '/')).toBe('15/01/2027')
  })
})
