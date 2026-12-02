import { afterEach, describe, expect, it } from 'vitest'
import { ACCENTS, applyAccent, loadAccent, saveAccent } from './accent'

afterEach(() => {
  localStorage.clear()
  applyAccent('violet')
})

describe('accent', () => {
  it('offers violet first, then blue, teal, pink and graphite', () => {
    expect(ACCENTS).toEqual(['violet', 'blue', 'teal', 'pink', 'graphite'])
  })

  it('is violet until one is chosen, and ignores what it does not know', () => {
    expect(loadAccent()).toBe('violet')
    localStorage.setItem('penny-accent', 'orange')
    expect(loadAccent()).toBe('violet')
  })

  it('remembers the choice in this browser and applies it to the page', () => {
    saveAccent('teal')
    expect(loadAccent()).toBe('teal')
    expect(document.documentElement.dataset.accent).toBe('teal')
  })

  it('leaves no trace for violet, the default', () => {
    saveAccent('pink')
    saveAccent('violet')
    expect(localStorage.getItem('penny-accent')).toBeNull()
    expect(document.documentElement.dataset.accent).toBeUndefined()
  })
})
