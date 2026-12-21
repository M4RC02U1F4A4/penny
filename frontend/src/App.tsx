import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { Route, Routes, useLocation } from 'react-router'
import { dropUserData, useAuthConfig, useMe } from './api/queries'
import { ApiError } from './api/client'
import { ErrorBoundary } from './components/ErrorBoundary'
import { ErrorNotice } from './components/ErrorNotice'
import { PeriodProvider } from './components/period'
import { Sidebar } from './components/Shell'
import { ShortcutsDialog, useShortcuts } from './components/Shortcuts'
import { language, resolveLanguage, setLanguage, ui } from './i18n'
import { forgetThisDevice } from './lib/push'
import { onSession } from './lib/session'
import { AccountPage } from './pages/AccountPage'
import { ApiDocsPage } from './pages/ApiDocsPage'
import { AccountDialog } from './pages/AccountPanel'
import { CategoriesPage } from './pages/CategoriesPage'
import { InvestmentsPage } from './pages/InvestmentsPage'
import { LoginPage } from './pages/LoginPage'
import { MerchantsPage } from './pages/MerchantsPage'
import { OverviewPage } from './pages/OverviewPage'
import { Page, PanelProvider, useTransactionPanel } from './pages/panels'
import { ConfirmProvider } from './components/Confirm'
import { PhoneNav } from './components/PhoneNav'
import { BudgetPage } from './pages/BudgetPage'
import { EventPage } from './pages/EventPage'
import { RecurringPage } from './pages/RecurringPage'
import { OwedPage } from './pages/owed/OwedPage'
import { ReportsPage } from './pages/ReportsPage'
import { SettingsPage } from './pages/SettingsPage'
import { TransactionsPage } from './pages/TransactionsPage'
// Last: the phone layout overrides the pages' own rules.
import './styles/phone.css'

/** A page whose drawing is still waiting for approval. */
function NotDrawn({ title }: { title: string }) {
  return (
    <Page title={title} phone={{}}>
      <div className="card empty">{ui.settings.notDrawn}</div>
    </Page>
  )
}

function Shell() {
  const [newAccount, setNewAccount] = useState(false)
  const openTx = useTransactionPanel()
  const keys = useShortcuts(openTx)
  const { pathname } = useLocation()
  return (
    <div className="app">
      <Sidebar onNewAccount={() => setNewAccount(true)} />
      <PhoneNav onNew={() => openTx(null)} onNewAccount={() => setNewAccount(true)} />
      {newAccount && <AccountDialog onClose={() => setNewAccount(false)} />}
      {keys.help && <ShortcutsDialog onClose={keys.closeHelp} />}
      <ErrorNotice />
      <main className="main">
        <ErrorBoundary resetKey={pathname} frame={(fallback) => <Page title={ui.app} phone={{}}>{fallback}</Page>}>
          <Routes>
            <Route path="/" element={<OverviewPage />} />
            <Route path="/movimenti" element={<TransactionsPage />} />
            <Route path="/investimenti" element={<InvestmentsPage />} />
            <Route path="/categorie" element={<CategoriesPage />} />
            <Route path="/resoconti" element={<ReportsPage />} />
            <Route path="/impostazioni" element={<SettingsPage />} />
            <Route path="/impostazioni/api" element={<ApiDocsPage />} />
            <Route path="/ricorrenze" element={<RecurringPage />} />
            <Route path="/da-ricevere" element={<OwedPage />} />
            <Route path="/budget" element={<BudgetPage />} />
            <Route path="/budget/eventi/:id" element={<EventPage />} />
            <Route path="/esercenti" element={<MerchantsPage />} />
            <Route path="/conti/:id" element={<AccountPage />} />
            <Route path="*" element={<NotDrawn title={ui.app} />} />
          </Routes>
        </ErrorBoundary>
      </main>
    </div>
  )
}

export function App() {
  const me = useMe()
  // Loads the server's time zone, so the app's today is the server's.
  useAuthConfig()
  const qc = useQueryClient()
  const signedOut = me.error instanceof ApiError && me.error.status === 401
  // The session is over (expired, disabled, deleted): its data goes with
  // it, and this browser stops receiving its notifications; the server's
  // list can no longer be reached (issue #218).
  useEffect(() => {
    if (!signedOut) return
    dropUserData(qc)
    void forgetThisDevice(false)
  }, [signedOut, qc])
  // Another tab signed out or in: drop this one's data and ask who is in.
  useEffect(
    () =>
      onSession(() => {
        dropUserData(qc)
        void qc.refetchQueries({ queryKey: ['me'] })
      }),
    [qc],
  )
  // The account's language, or the browser's before signing in or until one
  // is chosen (issue #154). Every page reads `ui` as it draws, and a new
  // /me draws them all again.
  const lang = resolveLanguage(signedOut ? null : me.data?.language)
  if (lang !== language) setLanguage(lang)
  // Asked again while signed out (coming back to the window), the query
  // starts over: the sign-in page stays, with what is typed (issue #258).
  const wasOut = useRef(false)
  if (!me.isLoading) wasOut.current = signedOut
  if (wasOut.current) return <LoginPage />
  if (me.isLoading) return null
  return (
    <PeriodProvider>
      <PanelProvider>
        <ConfirmProvider>
          <Shell />
        </ConfirmProvider>
      </PanelProvider>
    </PeriodProvider>
  )
}
