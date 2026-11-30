import { useEffect, type ReactNode } from 'react'
import { X } from 'lucide-react'
import { it } from '../i18n/it'

/** A centred dialog over a scrim (frame 14). Escape and the scrim close it. */
export function Modal({ title, icon, onClose, children, footer, width = 440 }: {
  title: ReactNode
  icon?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
  width?: number
}) {
  useEffect(() => {
    const key = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [onClose])
  return (
    <div className="scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" role="dialog" aria-modal="true" aria-label={typeof title === 'string' ? title : undefined} style={{ maxWidth: width }}>
        <div className="modal-hd">
          {icon}
          <h2>{title}</h2>
          <button type="button" className="icon-btn" aria-label={it.actions.close} onClick={onClose}>
            <X />
          </button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-ft">{footer}</div>}
      </div>
    </div>
  )
}
