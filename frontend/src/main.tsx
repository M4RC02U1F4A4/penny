import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import '@fontsource-variable/geist'
import './styles/tokens.css'
import './styles/base.css'
import './styles/shell.css'
import { App } from './App'
import { applyPrivate, loadPrivate } from './lib/privacy'
import { applyTheme, loadTheme } from './lib/theme'

applyTheme(loadTheme())
applyPrivate(loadPrivate())

const queryClient = new QueryClient({
  defaultOptions: { queries: { staleTime: 15_000, refetchOnWindowFocus: true } },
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
