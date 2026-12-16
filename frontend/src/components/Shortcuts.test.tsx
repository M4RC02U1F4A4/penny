import { act, render } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useShortcuts } from './Shortcuts'

function Host({ openTx, onHelp }: { openTx: (tx: null, preset?: object) => void; onHelp: (v: boolean) => void }) {
  const { help } = useShortcuts(openTx)
  onHelp(help)
  return <input aria-label="field" />
}

const press = (key: string, target: EventTarget = document.body, extra: KeyboardEventInit = {}) =>
  act(() => {
    target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...extra }))
  })

describe('keyboard shortcuts (issue #234)', () => {
  afterEach(() => document.querySelectorAll('.panel').forEach((n) => n.remove()))

  it('N opens a new movement, T a new transfer, ? the list', () => {
    const openTx = vi.fn()
    let help = false
    render(<Host openTx={openTx} onHelp={(v) => (help = v)} />)
    press('n')
    expect(openTx).toHaveBeenLastCalledWith(null)
    press('T', document.body, { shiftKey: true })
    expect(openTx).toHaveBeenLastCalledWith(null, { kind: 'transfer' })
    press('?', document.body, { shiftKey: true })
    expect(help).toBe(true)
  })

  it('leaves alone a key typed in a field, with a modifier, or while a panel is open', () => {
    const openTx = vi.fn()
    const { getByLabelText } = render(<Host openTx={openTx} onHelp={() => {}} />)
    press('n', getByLabelText('field'))
    press('n', document.body, { ctrlKey: true })
    press('n', document.body, { metaKey: true })
    const panel = document.createElement('section')
    panel.className = 'panel'
    document.body.append(panel)
    press('n')
    expect(openTx).not.toHaveBeenCalled()
  })
})
