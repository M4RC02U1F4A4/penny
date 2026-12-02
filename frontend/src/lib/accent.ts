// The accent colour is a choice of this browser, like the theme (canvas
// frame 55): it sets data-accent on the root, and styles/tokens.css gives
// each accent its own lilac, strong colour and ink. Violet, the default,
// is the root without the attribute.

export const ACCENTS = ['violet', 'blue', 'teal', 'pink', 'graphite'] as const
export type Accent = (typeof ACCENTS)[number]
const KEY = 'penny-accent'

export function loadAccent(): Accent {
  try {
    const v = localStorage.getItem(KEY)
    return ACCENTS.find((a) => a === v) ?? 'violet'
  } catch {
    return 'violet'
  }
}

export function applyAccent(a: Accent): void {
  if (a === 'violet') delete document.documentElement.dataset.accent
  else document.documentElement.dataset.accent = a
}

export function saveAccent(a: Accent): void {
  try {
    if (a === 'violet') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, a)
  } catch {
    // Private windows may refuse storage: the choice then lasts this page.
  }
  applyAccent(a)
}
