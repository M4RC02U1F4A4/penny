import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { Archive, BellOff, GitMerge, KeyRound, Trash2, UserX } from 'lucide-react'
import { ui } from '../i18n'

/** What a confirmation asks (issue #112): a title that names what goes, one
 * line on what follows, and the action. Archiving and disabling can be
 * undone, so their action is dark, not red (issue #182). */
export interface ConfirmOptions {
  title: string
  body?: ReactNode
  action?: string
  icon?: 'delete' | 'revoke' | 'archive' | 'merge' | 'device' | 'user'
}

const icons = { delete: Trash2, revoke: KeyRound, archive: Archive, merge: GitMerge, device: BellOff, user: UserX }
const calm = (o: ConfirmOptions) => o.icon === 'archive' || o.icon === 'user'

type Ask = (o: ConfirmOptions) => Promise<boolean>

const Ctx = createContext<Ask | null>(null)

/** The confirmations of the app, in place of the browser's: one at a time,
 * over everything, with Annulla focused so Enter never confirms by itself.
 * Escape and the scrim cancel. */
export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [req, setReq] = useState<(ConfirmOptions & { resolve: (ok: boolean) => void }) | null>(null)
  const ask = useCallback<Ask>((o) => new Promise((resolve) => setReq({ ...o, resolve })), [])
  const done = useCallback(
    (ok: boolean) => {
      req?.resolve(ok)
      setReq(null)
    },
    [req],
  )
  const cancel = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!req) return
    cancel.current?.focus()
    // Captured on window, so a dialog or panel underneath does not close too.
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.stopPropagation()
      done(false)
    }
    window.addEventListener('keydown', key, true)
    return () => window.removeEventListener('keydown', key, true)
  }, [req, done])
  return (
    <Ctx.Provider value={ask}>
      {children}
      {req && (
        <div className="scrim confirm-scrim" onMouseDown={(e) => e.target === e.currentTarget && done(false)}>
          <div className="modal confirm" role="alertdialog" aria-modal="true" aria-labelledby="confirm-title">
            <div className="confirm-hd">
              <span className={`ic confirm-ic ${calm(req) ? 'calm' : ''}`}>{(() => { const I = icons[req.icon ?? 'delete']; return <I /> })()}</span>
              <h2 id="confirm-title">{req.title}</h2>
            </div>
            {req.body && <div className="confirm-body">{req.body}</div>}
            <div className="modal-ft">
              <button type="button" className="btn" ref={cancel} onClick={() => done(false)}>
                {ui.actions.cancel}
              </button>
              <button type="button" className={`btn ${calm(req) ? 'dark' : 'red'}`} onClick={() => done(true)}>
                {(req.icon ?? 'delete') === 'delete' && <Trash2 />}
                {req.action ?? ui.actions.delete}
              </button>
            </div>
          </div>
        </div>
      )}
    </Ctx.Provider>
  )
}

/** Asks for a confirmation; resolves true when the action is confirmed. */
export function useConfirm(): Ask {
  const ask = useContext(Ctx)
  if (!ask) throw new Error('useConfirm outside ConfirmProvider')
  return ask
}
