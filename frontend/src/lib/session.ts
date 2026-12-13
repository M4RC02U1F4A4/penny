// The tabs of a browser share one session (issue #218): signing out or in
// in one tab is announced to the others, which drop the data they hold and
// ask /me again, landing on the login page or on the new user's data.

const CHANNEL = 'penny-session'

export type SessionEvent = 'signed-in' | 'signed-out'

const isEvent = (x: unknown): x is SessionEvent => x === 'signed-in' || x === 'signed-out'

/** A channel to the other tabs, or null in a browser without one. */
function channel(): BroadcastChannel | null {
  return typeof BroadcastChannel === 'function' ? new BroadcastChannel(CHANNEL) : null
}

/** Tells the other tabs that this one signed out or in. */
export function announce(event: SessionEvent): void {
  const c = channel()
  if (!c) return
  try {
    c.postMessage(event)
  } finally {
    c.close()
  }
}

/** Calls `fn` when another tab signs out or in; returns the way to stop. */
export function onSession(fn: (event: SessionEvent) => void): () => void {
  const c = channel()
  if (!c) return () => {}
  c.onmessage = (e: MessageEvent) => {
    if (isEvent(e.data)) fn(e.data)
  }
  return () => c.close()
}

/** Remembers the user a tab shows: true when /me answers another one than
 * before, whose data must go before anything is drawn. */
export function makeUserTracker(): (id: string) => boolean {
  let last: string | null = null
  return (id) => {
    const changed = last !== null && last !== id
    last = id
    return changed
  }
}
