import { useState, type CSSProperties, type KeyboardEvent, type ReactNode } from 'react'
import { Check, ChevronDown, ChevronRight, Search, X } from 'lucide-react'
import { ui } from '../i18n'
import { cap } from '../lib/dates'
import { usePopover } from '../lib/usePopover'
import '../styles/filters.css'

/** One choice of a filter menu. Pinned ones ("all", "none") stay on top
 * and through every search; parent indents a subcategory under its own. */
export interface MenuOption {
  value: string
  label: string
  pinned?: boolean
  parent?: string
  color?: string
  count?: number
}

const fold = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

/** The options a search keeps (issue #181): the pinned ones, those whose
 * name holds the query, and the parent of a subcategory that does. */
export function matchOptions(options: MenuOption[], query: string): MenuOption[] {
  const q = fold(query.trim())
  if (!q) return options
  const hit = new Set(options.filter((o) => !o.pinned && fold(o.label).includes(q)).map((o) => o.value))
  for (const o of options) if (hit.has(o.value) && o.parent) hit.add(o.parent)
  return options.filter((o) => o.pinned || hit.has(o.value))
}

/** The label with the searched part marked. */
function Marked({ text, query }: { text: string; query: string }): ReactNode {
  const q = fold(query.trim())
  const at = q ? fold(text).indexOf(q) : -1
  if (at < 0) return text
  return (
    <>
      {text.slice(0, at)}
      <mark>{text.slice(at, at + q.length)}</mark>
      {text.slice(at + q.length)}
    </>
  )
}

/** A filter chip of Movimenti with its own menu (canvas frame 58): a
 * search field when the list is long, a tick on the choice; on a phone it
 * rises from the bottom. A chosen value turns the chip dark, with a × that
 * clears it. */
export function FilterMenu({ label, value, options, onChange, placeholder, title, row }: {
  label: string
  value: string
  options: MenuOption[]
  onChange: (v: string) => void
  /** The search field's hint; no search without it. */
  placeholder?: string
  /** The heading of the phone sheet; the label by default. */
  title?: string
  /** A row of the phone's «Filtri» sheet instead of a chip (issue #201):
   * the name, then the value; it is cleared from its own choices. */
  row?: boolean
}) {
  const { open, setOpen, ref } = usePopover()
  const [query, setQuery] = useState('')
  const current = options.find((o) => o.value === value) ?? options[0]
  const set = value !== ''
  const shown = matchOptions(options, query)
  const close = () => {
    setOpen(false)
    setQuery('')
  }
  const pick = (v: string) => {
    onChange(v)
    close()
  }
  const keys = (e: KeyboardEvent) => {
    if (e.key === 'Escape') close()
    if (e.key === 'Enter') {
      e.preventDefault()
      const first = shown.find((o) => !o.pinned) ?? shown[0]
      if (first) pick(first.value)
    }
  }
  const firstFree = shown.findIndex((o) => !o.pinned)
  return (
    <div className="fmenu" ref={ref} onKeyDown={keys}>
      {row ? (
        <button type="button" className="frow" aria-expanded={open} aria-haspopup="menu" onClick={() => setOpen(true)}>
          <span>{label}</span>
          <span className={`frow-v ${set ? 'set' : ''}`}>
            {cap(current?.label ?? '')}
            <ChevronRight />
          </span>
        </button>
      ) : (
        <span className={`chip fchip ${set ? 'set' : ''}`} data-open={open || undefined}>
          <button type="button" className="fchip-open" aria-expanded={open} aria-haspopup="menu" onClick={() => (open ? close() : setOpen(true))}>
            <span className="muted">{label}:</span> <b>{current?.label}</b>
            {!set && <ChevronDown />}
          </button>
          {set && (
            <button type="button" className="fchip-x" aria-label={ui.filters.clear(label)} onClick={() => onChange('')}>
              <X />
            </button>
          )}
        </span>
      )}
      {open && (
        <>
          <div className="fmenu-scrim" onClick={close} />
          <div className="fmenu-pop" role="menu">
            <b className="fmenu-title">{title ?? label}</b>
            {placeholder && (
              <label className="fmenu-search">
                <Search />
                <input autoFocus value={query} onChange={(e) => setQuery(e.target.value)} placeholder={placeholder} aria-label={placeholder} />
              </label>
            )}
            <div className="fmenu-list">
              {shown.map((o, i) => (
                <div key={o.value} className="fmenu-row">
                  {i === firstFree && firstFree > 0 && <hr />}
                  <button
                    type="button"
                    role="menuitemradio"
                    aria-checked={o.value === value}
                    className={o.parent ? 'sub' : ''}
                    onClick={() => pick(o.value)}
                  >
                    <span className="fmenu-tick">{o.value === value && <Check />}</span>
                    {o.color && <span className="fmenu-dot" style={{ '--c': o.color } as CSSProperties} />}
                    <span className="fmenu-label">
                      <Marked text={cap(o.label)} query={query} />
                    </span>
                    {o.count !== undefined && <span className="fmenu-n">{o.count}</span>}
                  </button>
                </div>
              ))}
              {shown.length === 0 && <div className="fmenu-none">{ui.filters.noMatch}</div>}
            </div>
          </div>
        </>
      )}
    </div>
  )
}
