import { useState } from 'react'
import { Plus, Store } from 'lucide-react'
import type { Merchant } from '../api/types'
import { it } from '../i18n/it'

/** The merchant field of frame 13: matching merchants with their counts, and
 * "Crea «…»" when the name is new (the server creates it on save). */
export function MerchantInput({ id, value, onChange, merchants }: { id: string; value: string; onChange: (v: string) => void; merchants: Merchant[] }) {
  const [open, setOpen] = useState(false)
  const q = value.trim().toLowerCase()
  const matches = q ? merchants.filter((m) => m.name.toLowerCase().includes(q)).slice(0, 5) : []
  const exact = merchants.some((m) => m.name.toLowerCase() === q)
  const show = open && q !== '' && (matches.length > 0 || !exact)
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
        onBlur={() => setTimeout(() => setOpen(false), 120)}
      />
      {show && (
        <div className="combo-menu" role="listbox">
          {matches.map((m) => (
            <button type="button" role="option" aria-selected={m.name.toLowerCase() === q} key={m.id} onMouseDown={(e) => e.preventDefault()}
              onClick={() => { onChange(m.name); setOpen(false) }}>
              <Store />
              {m.name}
              <small>{it.form.movementsCount(m.transaction_count)}</small>
            </button>
          ))}
          {!exact && (
            <button type="button" role="option" aria-selected={false} onMouseDown={(e) => e.preventDefault()} onClick={() => setOpen(false)}>
              <Plus />
              {it.form.createMerchant(value.trim())}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
