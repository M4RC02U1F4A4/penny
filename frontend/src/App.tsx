import { Route, Routes } from 'react-router'
import { useMe } from './api/queries'
import { ApiError } from './api/client'
import { PeriodProvider } from './components/period'
import { Sidebar } from './components/Shell'
import { it } from './i18n/it'
import { AccountPanel } from './pages/AccountPanel'
import { CategoriesPage } from './pages/CategoriesPage'
import { InvestmentsPage } from './pages/InvestmentsPage'
import { OverviewPage } from './pages/OverviewPage'
import { Page, PanelProvider, useCustomPanel } from './pages/panels'
import { ReportsPage } from './pages/ReportsPage'
import { SettingsPage } from './pages/SettingsPage'
import { TransactionsPage } from './pages/TransactionsPage'

/** A page whose drawing is still waiting for approval. */
function NotDrawn({ title }: { title: string }) {
  return (
    <Page title={title}>
      <div className="card empty">{it.settings.notDrawn}</div>
    </Page>
  )
}

function Shell() {
  const panel = useCustomPanel()
  return (
    <div className="app">
      <Sidebar onNewAccount={() => panel.open(<AccountPanel onClose={panel.close} />)} />
      <main className="main">
        <Routes>
          <Route path="/" element={<OverviewPage />} />
          <Route path="/movimenti" element={<TransactionsPage />} />
          <Route path="/investimenti" element={<InvestmentsPage />} />
          <Route path="/categorie" element={<CategoriesPage />} />
          <Route path="/resoconti" element={<ReportsPage />} />
          <Route path="/impostazioni" element={<SettingsPage />} />
          <Route path="/ricorrenze" element={<NotDrawn title={it.nav.recurring} />} />
          <Route path="/esercenti" element={<NotDrawn title={it.nav.merchants} />} />
          <Route path="/conti/:id" element={<NotDrawn title={it.nav.accounts} />} />
          <Route path="*" element={<NotDrawn title={it.app} />} />
        </Routes>
      </main>
    </div>
  )
}

export function App() {
  const me = useMe()
  if (me.isLoading) return null
  if (me.error instanceof ApiError && me.error.status === 401) {
    // The login page is drawn (frame 7) and waits for approval before its code.
    return <div className="placeholder">{it.errors.unauthorized}</div>
  }
  return (
    <PeriodProvider>
      <PanelProvider>
        <Shell />
      </PanelProvider>
    </PeriodProvider>
  )
}
