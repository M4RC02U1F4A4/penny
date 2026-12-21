// When a new build may replace the page (issue #129): see updates.ts.

const IDLE_MS = 2 * 60_000
const FRESH_LOAD_MS = 30_000

/** Something on screen may hold what the user is typing: a dialog, a sheet,
 * or the side panel with its form; or a page says it holds something not
 * saved (the ticks of a statement check, issue #263). */
const BUSY = '[role="dialog"], [role="alertdialog"], .panel, [data-unsaved]'

export interface Gate {
  /** Runs `action` (an update or a reload) as soon as nothing can be lost. */
  whenSafe(action: () => void): void
  /** Tries the waiting action again: on a timer and when visibility changes. */
  tryRun(): void
  /** Records a click or a key press. */
  input(): void
}

/** The moment to reload: never while something is open; otherwise when the
 * page is hidden, when nobody has touched it for a while (a screen left on
 * still gets the new build), or right after a load, before the first touch. */
export function makeGate(now: () => number = Date.now): Gate {
  const loadedAt = now()
  let lastInput = 0
  let pending: (() => void) | null = null
  const tryRun = () => {
    if (!pending || document.querySelector(BUSY)) return
    const t = now()
    const hidden = document.visibilityState === 'hidden'
    const idle = t - Math.max(lastInput, loadedAt) >= IDLE_MS
    const fresh = lastInput === 0 && t - loadedAt < FRESH_LOAD_MS
    if (hidden || idle || fresh) {
      const run = pending
      pending = null
      run()
    }
  }
  return {
    whenSafe(action) {
      pending = action
      tryRun()
    },
    tryRun,
    input() {
      lastInput = now()
    },
  }
}
