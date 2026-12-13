// Push notifications (issue #156), imported by the service worker that
// vite-plugin-pwa generates (vite.config.ts, workbox.importScripts). The
// server sends { title, body, url, tag }, already in the user's language
// and never with an amount; a tap opens url in Penny.
self.addEventListener('push', (event) => {
  let m = {}
  try {
    m = event.data ? event.data.json() : {}
  } catch {
    m = { body: event.data ? event.data.text() : '' }
  }
  event.waitUntil(
    self.registration.showNotification(m.title || 'Penny', {
      body: m.body || '',
      tag: m.tag,
      data: { url: m.url || '/' },
      icon: '/pwa-192x192.png',
      badge: '/pwa-192x192.png',
    }),
  )
})

// Where a tap goes: a page of Penny's own, anything else (another site, a
// script URL, nonsense) opens the home page (issue #220).
function pageOf(raw) {
  const home = new URL('/', self.location.origin)
  try {
    const u = new URL(raw || '/', self.location.origin)
    return u.origin === home.origin ? u : home
  } catch {
    return home
  }
}

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = pageOf(event.notification.data && event.notification.data.url)
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      // A window already on that page comes forward as it is; any other is
      // left alone, as it may hold an open form, and a new one opens.
      const same = windows.find((w) => {
        try {
          const at = new URL(w.url)
          return at.origin === url.origin && at.pathname === url.pathname
        } catch {
          return false
        }
      })
      if (same && 'focus' in same) return same.focus()
      return self.clients.openWindow(url.href)
    }),
  )
})
