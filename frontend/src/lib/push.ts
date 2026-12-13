// Push notifications on this device (issue #156): subscribe with the
// server's VAPID key and register the subscription, or undo both. The
// service worker shows what arrives (public/push-sw.js).

import { del, get, post } from '../api/client'

/** The browser, then the system, from a user agent: ["Chrome", "Android"]. */
export function deviceLabel(ua: string): [string, string] {
  const browser = /Edg\//.test(ua) ? 'Edge' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : 'Browser'
  const os = /Android/.test(ua)
    ? 'Android'
    : /iPhone/.test(ua)
      ? 'iPhone'
      : /iPad/.test(ua)
        ? 'iPad'
        : /Windows/.test(ua)
          ? 'Windows'
          : /Mac OS X|Macintosh/.test(ua)
            ? 'Mac'
            : /Linux/.test(ua)
              ? 'Linux'
              : ''
  return [browser, os]
}

/** A base64url key as bytes, as pushManager.subscribe wants it. */
export function keyBytes(b64url: string): Uint8Array {
  const b64 = b64url.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(b64url.length / 4) * 4, '=')
  return Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))
}

/** Whether this browser can receive push notifications at all: on an
 * iPhone, only Penny added to the Home Screen can. */
export function pushSupported(): boolean {
  return typeof window !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
}

/** The service worker, or null when there is none within a few seconds
 * (the development server registers none). */
async function worker(): Promise<ServiceWorkerRegistration | null> {
  if (!pushSupported()) return null
  return Promise.race([navigator.serviceWorker.ready, new Promise<null>((r) => setTimeout(() => r(null), 4000))])
}

/** This device's subscription, if it has one. */
export async function currentSubscription(): Promise<PushSubscription | null> {
  const reg = await worker()
  return reg ? reg.pushManager.getSubscription() : null
}

/** Asks for permission, subscribes and registers this device. */
export async function enablePush(label: string, language: string): Promise<'ok' | 'denied' | 'unsupported'> {
  const reg = await worker()
  if (!reg) return 'unsupported'
  if ((await Notification.requestPermission()) !== 'granted') return 'denied'
  const { public_key } = await get<{ public_key: string }>('/push/key')
  const sub = (await reg.pushManager.getSubscription()) ?? (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(public_key) as BufferSource }))
  const json = sub.toJSON()
  await post('/push/subscriptions', { endpoint: json.endpoint, keys: json.keys, label, language })
  return 'ok'
}

/** Stops notifications here: the browser forgets the subscription and the
 * server the device (id, from GET /push/subscriptions). */
export async function disablePush(id: string | undefined): Promise<void> {
  const sub = await currentSubscription()
  if (sub) await sub.unsubscribe()
  if (id) await del(`/push/subscriptions/${id}`)
}

/** What forgetting a device needs of the server: this user's devices and
 * the way to remove one (GET and DELETE /push/subscriptions). */
export interface DeviceList {
  list: () => Promise<{ id: string; endpoint: string }[]>
  remove: (id: string) => Promise<void>
}

/** At most `ms` of `p`; null when it fails or takes longer. */
function within<T>(p: Promise<T>, ms: number): Promise<T | null> {
  return Promise.race([p.catch(() => null), new Promise<null>((r) => setTimeout(() => r(null), ms))])
}

/** This browser stops receiving the user's notifications (issue #218):
 * the server forgets the device, when `server` is given (the session is
 * still open), and the browser forgets the subscription. Best effort:
 * never throws, and each step waits at most `ms`. */
export async function forgetDevice(sub: PushSubscription, server: DeviceList | null, ms: number): Promise<void> {
  if (server) {
    await within(
      (async () => {
        const mine = (await server.list()).find((d) => d.endpoint === sub.endpoint)
        if (mine) await server.remove(mine.id)
      })(),
      ms,
    )
  }
  await within(sub.unsubscribe(), ms)
}

/** Before signing out, or once the session is over (`signedIn` false):
 * this browser's subscription, if any, goes. Never throws nor blocks for
 * more than a few seconds, offline included. */
export async function forgetThisDevice(signedIn: boolean, ms = 2000): Promise<void> {
  const sub = await within(currentSubscription(), ms)
  if (!sub) return
  const server: DeviceList = {
    list: () => get<{ items: { id: string; endpoint: string }[] }>('/push/subscriptions').then((r) => r.items),
    remove: (id) => del(`/push/subscriptions/${encodeURIComponent(id)}`),
  }
  await forgetDevice(sub, signedIn ? server : null, ms)
}
