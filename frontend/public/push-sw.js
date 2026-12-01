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

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = new URL((event.notification.data && event.notification.data.url) || '/', self.location.origin).href
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      for (const w of windows) {
        if ('focus' in w) return w.focus().then((f) => (f && 'navigate' in f ? f.navigate(url) : f))
      }
      return self.clients.openWindow(url)
    }),
  )
})
