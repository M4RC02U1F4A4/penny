// The side panel of the pages: one at a time, to the right of the page's
// body, under the top bar (frames 2 and 4).
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { useLocation } from 'react-router'
import { TopBar, type PhoneHeader } from '../components/Shell'
import type { Transaction } from '../api/types'
import { get } from '../api/client'
import { showError } from '../lib/notice'
import { TransactionPanel, type Preset } from './TransactionPanel'

// seq tells two openings apart, so a new movement opened right after one
// was saved starts empty (issue #234).
type PanelState = { kind: 'transaction'; tx: Transaction | null; preset?: Preset; seq?: number } | { kind: 'custom'; node: ReactNode } | null
let seq = 0

const Ctx = createContext<{ state: PanelState; set: (s: PanelState) => void } | null>(null)

export function PanelProvider({ children }: { children: ReactNode }) {
  const [state, set] = useState<PanelState>(null)
  // A panel belongs to the page that opened it.
  const { pathname } = useLocation()
  useEffect(() => set(null), [pathname])
  return <Ctx.Provider value={{ state, set }}>{children}</Ctx.Provider>
}

function usePanelCtx() {
  const c = useContext(Ctx)
  if (!c) throw new Error('panel outside PanelProvider')
  return c
}

/** Opens the transaction panel: an existing transaction (or transfer leg),
 * or a new one (null), possibly preset. A cashback opens its expense: it
 * changes only there (issue #110). */
export function useTransactionPanel() {
  const { set } = usePanelCtx()
  return (tx: Transaction | null, preset?: Preset) => {
    if (tx?.cashback_of) {
      void get<Transaction>(`/transactions/${tx.cashback_of}`).then((e) => set({ kind: 'transaction', tx: e })).catch(showError)
      return
    }
    set({ kind: 'transaction', tx, preset })
  }
}

export function useCustomPanel() {
  const { set } = usePanelCtx()
  return { open: (node: ReactNode) => set({ kind: 'custom', node }), close: () => set(null) }
}

export function useOpenTransactionId(): string | undefined {
  const { state } = usePanelCtx()
  return state?.kind === 'transaction' ? state.tx?.split_id ?? state.tx?.transfer_id ?? state.tx?.id : undefined
}

export function CurrentPanel() {
  const { state, set } = usePanelCtx()
  if (!state) return null
  if (state.kind === 'custom') return <>{state.node}</>
  return (
    <TransactionPanel
      key={`${state.tx?.id ?? 'new'}-${state.seq ?? 0}`}
      tx={state.tx}
      preset={state.preset}
      onClose={() => set(null)}
      onAnother={(preset) => set({ kind: 'transaction', tx: null, preset, seq: ++seq })}
      onDuplicate={() => state.tx && set({ kind: 'transaction', tx: null, preset: { copy: state.tx }, seq: ++seq })}
    />
  )
}

/** A page: its top bar, its body, and the side panel when one is open. */
/** A page: its header (on a phone, `phone` describes it: issue #165), and
 * its body. */
export function Page({ title, actions, phone, children, bodyClass = '' }: { title: ReactNode; actions?: ReactNode; phone?: PhoneHeader; children: ReactNode; bodyClass?: string }) {
  return (
    <>
      <TopBar title={title} phone={phone}>{actions}</TopBar>
      <div className="content">
        <div className={`body ${bodyClass}`}>{children}</div>
        <CurrentPanel />
      </div>
    </>
  )
}
