import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider, onlineManager } from '@tanstack/react-query'
import '@fontsource-variable/inter'
import '@fontsource-variable/bricolage-grotesque/opsz.css'
import './styles/tokens.css'
import './styles/base.css'
import './styles/shell.css'
import { App } from './App'
import { ErrorBoundary } from './components/ErrorBoundary'
import { ApiError } from './api/client'
import { applyPrivate, hideWhenAway, loadPrivate } from './lib/privacy'
import { applyAccent, loadAccent } from './lib/accent'
import { applyTheme, loadTheme } from './lib/theme'
import { registerUpdates } from './lib/updates'
import { watchVeil } from './lib/veil'

applyTheme(loadTheme())
applyAccent(loadAccent())
applyPrivate(loadPrivate())
hideWhenAway()
watchVeil()
registerUpdates()

// A 401 anywhere means the session may be over: ask /me, whose 401 brings
// back the login page and drops the data (App).
const recheckSession = (e: unknown) => {
  if (e instanceof ApiError && e.status === 401) void queryClient.invalidateQueries({ queryKey: ['me'] })
}

// Without a connection a request fails at once and says so (issue #129):
// the default networkMode, 'online', would pause it instead, leaving a blank
// page, and would send a saved form later on its own. Nothing is queued.
const offline = (e: unknown) => e instanceof ApiError && e.code === 'offline'
// TanStack Query assumes it starts online: an app opened without a
// connection would then see no change when it comes back, and ask nothing.
onlineManager.setOnline(navigator.onLine)

const queryClient: QueryClient = new QueryClient({
  defaultOptions: {
    queries: {
      networkMode: 'always',
      // With networkMode 'always' this is off by default: on, the pages
      // fetch again by themselves when the connection is back.
      refetchOnReconnect: true,
      staleTime: 15_000,
      refetchOnWindowFocus: true,
      // Asking again does not reopen a closed session, nor bring the
      // connection back: the queries ask again when it is back.
      retry: (n, e) => !(e instanceof ApiError && e.status === 401) && !offline(e) && n < 3,
    },
    mutations: { networkMode: 'always' },
  },
  queryCache: new QueryCache({ onError: (e, q) => q.queryKey[0] !== 'me' && recheckSession(e) }),
  mutationCache: new MutationCache({ onError: recheckSession }),
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        {/* The last resort, when even the shell cannot be drawn. */}
        <ErrorBoundary>
          <App />
        </ErrorBoundary>
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
