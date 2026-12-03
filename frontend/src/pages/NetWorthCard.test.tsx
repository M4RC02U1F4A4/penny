import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ui } from '../i18n'
import { veil } from '../lib/veil'
import { NetWorthCard } from './OverviewPage'

vi.mock('../api/queries', async (orig) => ({
  ...(await orig<typeof import('../api/queries')>()),
  useFirstOpening: () => '2026-01-01',
  useNetWorth: () => ({ data: [{ date: '2026-11-30', value: 1_250_000 }] }),
  useNetWorthFull: () => ({ data: { accounts: [] } }),
  useAccounts: () => ({ data: [] }),
}))

const phoneApp = (on: boolean) =>
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: on,
    media: q,
    addEventListener: () => {},
    removeEventListener: () => {},
  }))

const card = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <NetWorthCard />
      </MemoryRouter>
    </QueryClientProvider>,
  ).container.querySelector('.card.nw')!

afterEach(() => {
  vi.unstubAllGlobals()
  veil.hide()
})

describe('NetWorthCard in the phone app', () => {
  it('starts blurred and its eye shows it, then hides it again', async () => {
    phoneApp(true)
    const c = card()
    expect(c.classList.contains('veiled')).toBe(true)
    await userEvent.click(screen.getByRole('button', { name: ui.privacy.showNetWorth }))
    expect(c.classList.contains('veiled')).toBe(false)
    await userEvent.click(screen.getByRole('button', { name: ui.privacy.hideNetWorth }))
    expect(c.classList.contains('veiled')).toBe(true)
  })

  it('keeps the chart from reading its values aloud while blurred', () => {
    phoneApp(true)
    const c = card()
    expect(c.querySelector('svg[role="img"]')?.getAttribute('aria-label')).toBeNull()
  })

  it('has no eye and no blur outside the installed phone app', () => {
    phoneApp(false)
    const c = card()
    expect(c.classList.contains('veiled')).toBe(false)
    expect(screen.queryByRole('button', { name: ui.privacy.showNetWorth })).toBeNull()
  })
})
