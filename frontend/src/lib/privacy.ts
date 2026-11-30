// "Nascondi gli importi": a choice of this browser, like the theme. When on,
// <html> carries the class `private` and the stylesheet blurs every amount;
// what no style can blur (tooltips, labels) asks usePrivate.
import { useSyncExternalStore } from 'react'

const KEY = 'penny-private'
const listeners = new Set<() => void>()

export function loadPrivate(): boolean {
  try {
    return localStorage.getItem(KEY) === '1'
  } catch {
    return false
  }
}

export function applyPrivate(on: boolean): void {
  document.documentElement.classList.toggle('private', on)
  for (const l of listeners) l()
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

/** Whether the amounts are hidden now. */
export function usePrivate(): boolean {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => document.documentElement.classList.contains('private'),
  )
}
