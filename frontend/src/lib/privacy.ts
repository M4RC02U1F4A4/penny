// "Nascondi gli importi": a choice of this browser, like the theme. When on,
// <html> carries the class `private` and the stylesheet blurs every amount.

const KEY = 'penny-private'

export function loadPrivate(): boolean {
  try {
    return localStorage.getItem(KEY) === '1'
  } catch {
    return false
  }
}

export function applyPrivate(on: boolean): void {
  document.documentElement.classList.toggle('private', on)
}

export function savePrivate(on: boolean): void {
  try {
    if (on) localStorage.setItem(KEY, '1')
    else localStorage.removeItem(KEY)
  } catch {
    // Private windows may refuse storage: the choice then lasts this page.
  }
  applyPrivate(on)
}
