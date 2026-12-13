import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { ErrorBoundary } from './ErrorBoundary'

function Boom({ when }: { when: boolean }): string {
  if (when) throw new Error('boom')
  return 'fine'
}

afterEach(() => vi.restoreAllMocks())

describe('ErrorBoundary (issue #217)', () => {
  it('shows what went wrong and offers to reload when a child throws', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    render(
      <ErrorBoundary resetKey="/">
        <Boom when />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('alert').textContent).toContain(ui.errors.fallback)
    expect(screen.getByRole('button', { name: ui.actions.reload })).toBeTruthy()
  })
  it('draws the page again when the route changes', () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const { rerender } = render(
      <ErrorBoundary resetKey="/a">
        <Boom when />
      </ErrorBoundary>,
    )
    rerender(
      <ErrorBoundary resetKey="/b">
        <Boom when={false} />
      </ErrorBoundary>,
    )
    expect(screen.queryByRole('alert')).toBeNull()
    expect(screen.getByText('fine')).toBeTruthy()
  })
})
