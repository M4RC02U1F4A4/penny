// The theme is a choice of this browser (frame 14, "Vale solo per questo
// browser"): light, dark, or the system's.

export type Theme = 'light' | 'dark' | 'system'
const KEY = 'penny-theme'

export function loadTheme(): Theme {
  try {
    const v = localStorage.getItem(KEY)
    return v === 'light' || v === 'dark' ? v : 'system'
  } catch {
    return 'system'
  }
}

// The phone's status bar takes the page's background, the --surface of
// styles/tokens.css. index.html has one theme-color per system scheme; a
// chosen theme gives both the same colour.
const BAR = { light: '#f7f7f7', dark: '#101012' }

export function applyTheme(t: Theme): void {
  if (t === 'system') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = t
  for (const m of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')) {
    const scheme = m.getAttribute('media')?.includes('dark') ? 'dark' : 'light'
    m.content = BAR[t === 'system' ? scheme : t]
  }
}

export function saveTheme(t: Theme): void {
  try {
    if (t === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, t)
  } catch {
    // Private windows may refuse storage: the choice then lasts this page.
  }
  applyTheme(t)
}
