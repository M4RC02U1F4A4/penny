import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import '@fontsource-variable/geist'
import '@fontsource-variable/geist-mono'
import './styles/tokens.css'
import './styles/base.css'
import './styles/shell.css'
import { App } from './App'
import { ApiError } from './api/client'
import { applyPrivate, loadPrivate } from './lib/privacy'
import { applyTheme, loadTheme } from './lib/theme'

applyTheme(loadTheme())
applyPrivate(loadPrivate())

// A 401 anywhere means the session may be over: ask /me, whose 401 brings
// back the login page and drops the data (App).
const recheckSession = (e: unknown) => {
  if (e instanceof ApiError && e.status === 401) void queryClient.invalidateQueries({ queryKey: ['me'] })
}

const queryClient: QueryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      refetchOnWindowFocus: true,
      // Asking again does not reopen a closed session.
      retry: (n, e) => !(e instanceof ApiError && e.status === 401) && n < 3,
    },
  },
  queryCache: new QueryCache({ onError: (e, q) => q.queryKey[0] !== 'me' && recheckSession(e) }),
  mutationCache: new MutationCache({ onError: recheckSession }),
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
