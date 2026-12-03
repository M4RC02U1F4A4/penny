// The net worth veil (issue #197): in the installed app on a phone, the net
// worth card starts blurred, an eye in the card shows it, and it blurs again
// by itself. A web page cannot hide what the iPhone's app switcher shows (the
// snapshot is taken before the page can repaint, see hideWhenAway), so the
// card is kept blurred most of the time instead: whenever the app starts,
// 30 seconds after being shown, and on coming back after 2 minutes away.
import { useSyncExternalStore } from 'react'
import { installed, usePrivate } from './privacy'
import { usePhone } from './usePhone'

/** How long the net worth stays shown. */
export const SHOWN_MS = 30_000
/** How long away from the app veils it again on return. */
export const AWAY_MS = 120_000

export interface Veil {
  veiled(): boolean
  show(): void
  hide(): void
  /** The app went to the background. */
  away(): void
  /** The app is in front again. */
  back(): void
  subscribe(l: () => void): () => void
}

export function createVeil(now: () => number = Date.now): Veil {
  let veiled = true
  let shownAt = 0
  let awayAt: number | null = null
  let timer: ReturnType<typeof setTimeout> | undefined
  const listeners = new Set<() => void>()
  const set = (v: boolean) => {
    clearTimeout(timer)
    timer = undefined
    if (veiled === v) return
    veiled = v
    for (const l of listeners) l()
  }
  const hide = () => set(true)
  return {
    veiled: () => veiled,
    show() {
      set(false)
      shownAt = now()
      timer = setTimeout(hide, SHOWN_MS)
    },
    hide,
    away() {
      awayAt ??= now()
    },
    back() {
      const t = now()
      const longAway = awayAt !== null && t - awayAt > AWAY_MS
      awayAt = null
      // Timers stop while a phone app is suspended: count the time here.
      if (longAway || t - shownAt >= SHOWN_MS) hide()
    },
    subscribe(l) {
      listeners.add(l)
      return () => listeners.delete(l)
    },
  }
}

/** The one veil of the page; a reload starts veiled. */
export const veil = createVeil()

/** Follows the app going to the background and coming back. */
export function watchVeil(): void {
  document.addEventListener('visibilitychange', () => (document.visibilityState === 'hidden' ? veil.away() : veil.back()))
  window.addEventListener('pagehide', () => veil.away())
  window.addEventListener('pageshow', () => veil.back())
}

/** Whether the net worth card is veiled here and now, and its eye. The veil
 * applies only in the installed app at phone width, and steps aside while
 * the header's eye hides every amount. */
export function useNetWorthVeil(): { active: boolean; veiled: boolean; toggle: () => void } {
  const phone = usePhone()
  const hidden = usePrivate()
  const veiled = useSyncExternalStore(veil.subscribe, veil.veiled)
  const active = phone && installed() && !hidden
  return {
    active,
    veiled: active && veiled,
    toggle: () => (veil.veiled() ? veil.show() : veil.hide()),
  }
}
