import react from '@vitejs/plugin-react'
import { loadEnv } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'
import { defineConfig } from 'vitest/config'

// The only default of the frontend's configuration: where the dev server
// sends /api when VITE_API_TARGET is not set.
const DEFAULT_API_TARGET = 'http://localhost:8080'

// The app's top-level routes (App.tsx) besides `/`: the only paths the
// service worker answers with the app shell when they are opened. Anything
// else goes to the network, where the server still serves the shell for an
// unknown path: online nothing changes, offline only these open. A new
// top-level route in App.tsx goes here too (src/routes.test.ts checks).
const APP_ROUTES = ['movimenti', 'investimenti', 'categorie', 'resoconti', 'impostazioni', 'ricorrenze', 'da-ricevere', 'esercenti', 'conti', 'budget']

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', 'VITE_')
  return {
    plugins: [
      react(),
      VitePWA({
        // "prompt", not "autoUpdate", even though nobody is asked: main.tsx
        // answers onNeedRefresh itself (lib/updates.ts), so the new worker
        // takes over only when nothing can be lost, and the reload follows
        // its activation. With autoUpdate the plugin never calls
        // onNeedRefresh and the only way in is a reload from whichever tab
        // saw the activation.
        registerType: 'prompt',
        // Registered from main.tsx, with the update hooks next to it.
        injectRegister: false,
        includeAssets: ['favicon.png', 'apple-touch-icon.png', 'logo.png'],
        manifest: {
          name: 'Penny',
          short_name: 'Penny',
          description: 'Finanze personali',
          lang: 'it',
          start_url: '/',
          scope: '/',
          display: 'standalone',
          // The light --surface (styles/tokens.css): the splash screen and
          // the bar before the page sets its own theme-color.
          theme_color: '#f1f0f5',
          background_color: '#f1f0f5',
          icons: [
            { src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' },
            { src: 'pwa-512x512.png', sizes: '512x512', type: 'image/png' },
            { src: 'maskable-512x512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
          ],
        },
        workbox: {
          // Only the app shell is precached. The API is never cached: no
          // financial data is kept on the device by the worker.
          globPatterns: ['**/*.{js,css,html,png,svg,woff2}'],
          navigateFallback: '/index.html',
          // Workbox matches pathname and search, hence the `?` in the tail.
          navigateFallbackAllowlist: [/^\/(\?|$)/, new RegExp(`^/(${APP_ROUTES.join('|')})(/|\\?|$)`)],
          cleanupOutdatedCaches: true,
          // Shows push notifications and opens the page a tap asks for
          // (issue #156): public/push-sw.js.
          importScripts: ['push-sw.js'],
          // Pinned, so that no later caching rule can ever reach the API.
          runtimeCaching: [
            {
              urlPattern: ({ url }) => url.pathname.startsWith('/api/') || url.pathname === '/healthz' || url.pathname === '/readyz',
              handler: 'NetworkOnly',
            },
          ],
        },
      }),
    ],
    server: {
      proxy: {
        // The Host header stays the browser's: the API refuses a write whose
        // Origin is not its own host (CSRF), as it would in production.
        '/api': { target: env.VITE_API_TARGET || DEFAULT_API_TARGET, changeOrigin: false },
      },
    },
    test: {
      environment: 'jsdom',
      setupFiles: ['./src/test/setup.ts'],
    },
  }
})
