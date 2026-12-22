import { useEffect, useRef, useState } from 'react'
import { Keyboard } from 'lucide-react'
import { ui } from '../i18n'
import type { Preset } from '../pages/TransactionPanel'
import { Modal } from './Modal'

// Keyboard shortcuts on a computer (issue #234): N a new movement, T a new
// transfer, ? their list. "/" for the search lives with the search box.

/** The modifier that goes with Enter: ⌘ on a Mac, Ctrl elsewhere. */
export const modKey = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent) ? '⌘' : 'Ctrl'

/** A key typed where it means nothing else: not in a field, not with a
 * modifier, not while a dialog or a panel is open. */
export function freeKey(e: KeyboardEvent): boolean {
  if (e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return false
  const t = e.target as HTMLElement | null
  if (t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))) return false
  return !document.querySelector('.scrim, .panel')
}

export function useShortcuts(openTx: (tx: null, preset?: Preset) => void): { help: boolean; closeHelp: () => void } {
  const [help, setHelp] = useState(false)
  const open = useRef(openTx)
  useEffect(() => {
    open.current = openTx
  })
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (!freeKey(e)) return
      const k = e.key.toLowerCase()
      if (k === 'n') open.current(null)
      else if (k === 't') open.current(null, { kind: 'transfer' })
      else if (e.key === '?') setHelp(true)
      else return
      e.preventDefault()
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [])
  return { help, closeHelp: () => setHelp(false) }
}

/** The list of the shortcuts, opened with "?". */
export function ShortcutsDialog({ onClose }: { onClose: () => void }) {
  const s = ui.shortcuts
  const rows: [string[], string][] = [
    [['N'], s.newMovement],
    [['T'], s.newTransfer],
    [['/'], s.search],
    [['?'], s.help],
  ]
  const panel: [string[], string][] = [
    [[modKey, '↵'], s.save],
    [[modKey, '⇧', '↵'], s.saveAndNew],
    [[modKey, 'D'], s.duplicate],
    [['Esc'], s.close],
  ]
  const list = (items: [string[], string][]) => (
    <dl className="keys">
      {items.map(([keys, what]) => (
        <div key={what}>
          <dt>{keys.map((k) => <kbd key={k}>{k}</kbd>)}</dt>
          <dd>{what}</dd>
        </div>
      ))}
    </dl>
  )
  return (
    <Modal title={s.title} icon={<span className="ic"><Keyboard /></span>} onClose={onClose} width={420}>
      {list(rows)}
      <h3 className="keys-h">{s.inPanel}</h3>
      {list(panel)}
    </Modal>
  )
}
