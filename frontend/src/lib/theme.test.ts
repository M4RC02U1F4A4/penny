import { afterEach, describe, expect, it } from 'vitest'
import { applyTheme } from './theme'

afterEach(() => applyTheme('system'))

describe('theme', () => {
  it('gives the status bar the colour of the theme in use', () => {
    document.head.innerHTML =
      '<meta name="theme-color" media="(prefers-color-scheme: light)" content="#f7f7f7">' +
      '<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#101012">'
    const bars = () => [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')].map((m) => m.content)
    applyTheme('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(bars()).toEqual(['#101012', '#101012'])
    applyTheme('light')
    expect(bars()).toEqual(['#f7f7f7', '#f7f7f7'])
    applyTheme('system')
    expect(document.documentElement.dataset.theme).toBeUndefined()
    expect(bars()).toEqual(['#f7f7f7', '#101012'])
  })
})
