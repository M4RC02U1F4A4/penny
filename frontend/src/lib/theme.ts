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

export function applyTheme(t: Theme): void {
  if (t === 'system') delete document.documentElement.dataset.theme
  else document.documentElement.dataset.theme = t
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
