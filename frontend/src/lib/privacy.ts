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

/** The installed app, opened from the home screen rather than a tab. */
const installed = () => window.matchMedia?.('(display-mode: standalone)').matches ?? false

/** Blurs the amounts while the app is away (issue #129): the phone's app
 * switcher shows a picture of the last screen, and it must not show the
 * amounts. Coming back restores the user's own choice. The page going
 * hidden counts everywhere; losing focus only in the installed app, where
 * it comes first on the way to the app switcher (on a desktop it would blur
 * the amounts whenever another window is in front). */
export function hideWhenAway(): void {
  const away = () => applyPrivate(true)
  const back = () => applyPrivate(loadPrivate())
  document.addEventListener('visibilitychange', () => (document.visibilityState === 'hidden' ? away() : back()))
  window.addEventListener('pagehide', away)
  window.addEventListener('pageshow', back)
  window.addEventListener('blur', () => installed() && away())
  window.addEventListener('focus', () => document.visibilityState === 'visible' && back())
}
