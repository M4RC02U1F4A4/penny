import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { serve } from './test/app'

afterEach(() => vi.unstubAllGlobals())

describe('App', () => {
  it('keeps what is typed in the sign-in form while it asks who is in again (issue #258)', async () => {
    let asked = 0
    serve({ '/me': () => { asked++; return 401 }, '/auth/config': { registration: 'closed', time_zone: 'Europe/Rome', version: 'dev' } })
    const client = new QueryClient()
    render(<QueryClientProvider client={client}><MemoryRouter><App /></MemoryRouter></QueryClientProvider>)
    const field = await waitFor(() => {
      const el = document.querySelector<HTMLInputElement>('input[autocomplete="username"]')
      expect(el).toBeTruthy()
      return el!
    })
    await userEvent.type(field, 'alice')
    await act(() => client.refetchQueries({ queryKey: ['me'] }))
    expect(asked).toBeGreaterThan(1)
    expect(document.querySelector<HTMLInputElement>('input[autocomplete="username"]')!.value).toBe('alice')
    expect(screen.queryByRole('navigation')).toBeNull()
  })
})
