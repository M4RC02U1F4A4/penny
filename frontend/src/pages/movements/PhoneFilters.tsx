import type { ReactNode } from 'react'
import { SlidersHorizontal } from 'lucide-react'
import { ui } from '../../i18n'
import { usePopover } from '../../lib/usePopover'

/** The «Filtri» button next to the phone's search (canvas frame 70, issue
 * #201), with the number of active filters; it opens a sheet with one row
 * per filter, «Azzera» and a button that closes it. */
export function FilterSheet({ count, onReset, done, children }: { count: number; onReset: () => void; done: string; children: ReactNode }) {
  const { open, setOpen, ref } = usePopover()
  return (
    <div className="fmenu fsheet" ref={ref} onKeyDown={(e) => e.key === 'Escape' && setOpen(false)}>
      <button type="button" className="fsheet-btn" aria-label={ui.filters.title} aria-expanded={open} onClick={() => setOpen(!open)}>
        <SlidersHorizontal />
        {count > 0 && <span className="fsheet-n">{count}</span>}
      </button>
      {open && (
        <>
          <div className="fmenu-scrim" onClick={() => setOpen(false)} />
          <div className="fmenu-pop fsheet-pop" role="dialog" aria-label={ui.filters.title}>
            <div className="fsheet-hd">
              <b className="fmenu-title">{ui.filters.title}</b>
              <button type="button" className="fsheet-reset" onClick={onReset}>
                {ui.filters.reset}
              </button>
            </div>
            {children}
            <button type="button" className="btn dark fsheet-done" onClick={() => setOpen(false)}>
              {done}
            </button>
          </div>
        </>
      )}
    </div>
  )
}
