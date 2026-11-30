import { CircleAlert, X } from 'lucide-react'
import { it } from '../i18n/it'
import { dismissError, useNotice } from '../lib/notice'

/** The error of an action with no form to show it in, above the page. */
export function ErrorNotice() {
  const n = useNotice()
  if (!n) return null
  return (
    <div key={n.id} className="form-error with-icon notice" role="alert">
      <CircleAlert />
      <span>{n.text}</span>
      <button type="button" className="icon-btn" aria-label={it.actions.close} onClick={dismissError}>
        <X />
      </button>
    </div>
  )
}
