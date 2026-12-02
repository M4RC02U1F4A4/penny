import { act, render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ConfirmProvider, useConfirm, type ConfirmOptions } from './Confirm'

function Asker({ o, onAnswer }: { o: ConfirmOptions; onAnswer: (ok: boolean) => void }) {
  const ask = useConfirm()
  return (
    <button type="button" onClick={async () => onAnswer(await ask(o))}>
      ask
    </button>
  )
}

const open = async (o: ConfirmOptions) => {
  let answer: boolean | undefined
  render(
    <ConfirmProvider>
      <Asker o={o} onAnswer={(ok) => (answer = ok)} />
    </ConfirmProvider>,
  )
  await act(async () => screen.getByText('ask').click())
  return () => answer
}

describe('the confirmation dialog (issue #182)', () => {
  it('asks to archive with a dark button, not the red one', async () => {
    const answer = await open({ title: 'Archiviare il conto «Contanti»?', action: 'Archivia', icon: 'archive' })
    const go = screen.getByRole('button', { name: 'Archivia' })
    expect(go.className).toContain('dark')
    expect(go.className).not.toContain('red')
    await act(async () => go.click())
    expect(answer()).toBe(true)
  })
  it('keeps the red button to delete', async () => {
    await open({ title: 'Eliminare il movimento?' })
    expect(screen.getByRole('button', { name: /Elimina/ }).className).toContain('red')
  })
})
