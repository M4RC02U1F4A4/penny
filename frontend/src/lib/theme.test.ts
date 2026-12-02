import { afterEach, describe, expect, it } from 'vitest'
import { applyTheme } from './theme'

afterEach(() => applyTheme('system'))

describe('theme', () => {
  it('gives the status bar the colour of the theme in use', () => {
    document.head.innerHTML =
      '<meta name="theme-color" media="(prefers-color-scheme: light)" content="#f1f0f5">' +
      '<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#0d0d12">'
    const bars = () => [...document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')].map((m) => m.content)
    applyTheme('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(bars()).toEqual(['#0d0d12', '#0d0d12'])
    applyTheme('light')
    expect(bars()).toEqual(['#f1f0f5', '#f1f0f5'])
    applyTheme('system')
    expect(document.documentElement.dataset.theme).toBeUndefined()
    expect(bars()).toEqual(['#f1f0f5', '#0d0d12'])
  })
})
