// New releases arrive without asking anyone (issue #129). The service worker
// is registered with vite-plugin-pwa's "prompt" flow: a newer build installs
// in the background and waits, onNeedRefresh fires, and we answer it with
// updateSW(true), which lets the waiting worker take over; once it has, the
// plugin calls onNeedReload and the page reloads. Until then the old worker
// keeps serving the old build whole, so a page never mixes old and new
// chunks.
//
// Both steps wait for a moment when nothing can be lost (updateGate.ts).
// The browser looks for a new worker only on a full load, and the app never
// reloads by itself, so we also ask every few minutes and whenever the app
// comes back to the foreground.
import { registerSW } from 'virtual:pwa-register'
import { makeGate } from './updateGate'

const CHECK_MS = 5 * 60_000
const RETRY_MS = 15_000

/** Registers the service worker and keeps the app on the latest build. */
export function registerUpdates(): void {
  if (!('serviceWorker' in navigator)) return
  const gate = makeGate()
  for (const type of ['pointerdown', 'keydown']) {
    window.addEventListener(type, gate.input, { capture: true, passive: true })
  }
  document.addEventListener('visibilitychange', gate.tryRun)
  setInterval(gate.tryRun, RETRY_MS)

  const updateSW = registerSW({
    immediate: true,
    onNeedRefresh() {
      gate.whenSafe(() => void updateSW(true))
    },
    // Our update or another tab's took control: reload, at a safe moment.
    onNeedReload() {
      gate.whenSafe(() => window.location.reload())
    },
    onRegisteredSW(_url, registration) {
      if (!registration) return
      // A fetch of sw.js, never cached (backend static.go); its precache
      // list changes with every build, so any new release is seen.
      const check = () => {
        if (document.visibilityState !== 'visible' || !navigator.onLine || registration.installing) return
        registration.update().catch(() => {
          // Offline or the server is restarting: the next check retries.
        })
      }
      setInterval(check, CHECK_MS)
      document.addEventListener('visibilitychange', check)
    },
  })
}
