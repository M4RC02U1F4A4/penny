import { useState } from 'react'
import { Plus, Store } from 'lucide-react'
import type { Merchant } from '../api/types'
import { ui } from '../i18n'
import { matches } from '../lib/search'

/** The merchant field of frame 13: matching merchants with their counts, and
 * "Crea «…»" when the name is new (the server creates it on save). */
export function MerchantInput({ id, value, onChange, merchants }: { id: string; value: string; onChange: (v: string) => void; merchants: Merchant[] }) {
  const [open, setOpen] = useState(false)
  const q = value.trim().toLowerCase()
  // Found ignoring accents; exact, like the server, only ignoring case.
  const found = q ? merchants.filter((m) => matches(m.name, q)).slice(0, 5) : []
  const exact = merchants.some((m) => m.name.toLowerCase() === q)
  const show = open && q !== '' && (found.length > 0 || !exact)
  return (
    <div className="combo">
      <input
        id={id}
        className="input"
        value={value}
        autoComplete="off"
        role="combobox"
        aria-expanded={show}
        onChange={(e) => {
          onChange(e.target.value)
          setOpen(true)
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={(e) => {
          // Escape closes the menu, not the panel around it (issue #234).
          if (e.key !== 'Escape' || !show) return
          e.preventDefault()
          e.stopPropagation()
          setOpen(false)
        }}
        onBlur={() => setTimeout(() => setOpen(false), 120)}
      />
      {show && (
        <div className="combo-menu" role="listbox">
          {found.map((m) => (
            <button type="button" role="option" aria-selected={m.name.toLowerCase() === q} key={m.id} onMouseDown={(e) => e.preventDefault()}
              onClick={() => { onChange(m.name); setOpen(false) }}>
              <Store />
              {m.name}
              <small>{ui.form.movementsCount(m.transaction_count)}</small>
            </button>
          ))}
          {!exact && (
            <button type="button" role="option" aria-selected={false} onMouseDown={(e) => e.preventDefault()} onClick={() => setOpen(false)}>
              <Plus />
              {ui.form.createMerchant(value.trim())}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
