import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { errorText } from '../i18n'
import { ApiDocsPage } from './ApiDocsPage'
import { PanelProvider } from './panels'

afterEach(() => vi.unstubAllGlobals())

const page = () =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>
        <PanelProvider>
          <ApiDocsPage />
        </PanelProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  )

describe('ApiDocsPage (issue #217)', () => {
  it('shows the load error when the server answers with a problem', async () => {
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ code: 'rate_limited', detail: 'slow down' }), { status: 429 }))
    page()
    expect((await screen.findByRole('alert')).textContent).toBe(errorText('rate_limited'))
  })
  it('shows an error, not a blank page, for an answer that is not a document', async () => {
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ hello: 'world' }), { status: 200 }))
    page()
    expect((await screen.findByRole('alert')).textContent).toBe(errorText(undefined))
  })
})
