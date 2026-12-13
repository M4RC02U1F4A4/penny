import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { useCapitalFlows, useEvent, useWrite } from './queries'

describe('useWrite (issue #219)', () => {
  it('refreshes the data after a failed write too: a first step may have gone through', async () => {
    const qc = new QueryClient()
    qc.setQueryData(['accounts', false], [])
    const invalidate = vi.spyOn(qc, 'invalidateQueries')
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useWrite(async () => Promise.reject(new Error('link failed'))), { wrapper })
    const onError = vi.fn()
    act(() => result.current.mutate(undefined, { onError }))
    await waitFor(() => expect(onError).toHaveBeenCalled())
    expect(invalidate).toHaveBeenCalled()
  })
})

describe('useCapitalFlows (issue #220)', () => {
  it('reads every page of movements, and keeps only money paid in or taken out', async () => {
    // 450 movements of an investment account: one transfer leg in three.
    const all = Array.from({ length: 450 }, (_, i) => ({
      id: `t${i}`, date: '2026-06-01', amount: 1000, transfer_id: i % 3 === 0 ? `x${i}` : null, capital_flow: false,
    }))
    vi.stubGlobal('fetch', async (url: string) => {
      const q = new URL(url, 'http://x').searchParams
      const limit = Number(q.get('limit'))
      const from = q.get('cursor') ? Number(q.get('cursor')) : 0
      const next = from + limit < all.length ? String(from + limit) : null
      return new Response(JSON.stringify({ items: all.slice(from, from + limit), next_cursor: next, totals: { count: all.length, income: 0, expenses: 0 } }), { status: 200 })
    })
    const qc = new QueryClient()
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useCapitalFlows('inv', '2026-01-01', undefined, true), { wrapper })
    await waitFor(() => expect(result.current).not.toBeNull())
    expect(result.current!.length).toBe(150)
    vi.unstubAllGlobals()
  })
  it('gives nothing until every page is there', () => {
    const qc = new QueryClient()
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useCapitalFlows('inv', undefined, undefined, false), { wrapper })
    expect(result.current).toBeNull()
  })
})

describe('an id from the address in an API path (issue #220)', () => {
  it('is encoded, so it stays one segment of the path', async () => {
    const urls: string[] = []
    vi.stubGlobal('fetch', async (url: string) => {
      urls.push(url)
      return new Response('{}', { status: 200 })
    })
    const qc = new QueryClient()
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useEvent('../users?x=1'), { wrapper })
    await waitFor(() => expect(result.current.isSuccess).toBe(true))
    expect(urls).toEqual(['/api/v1/events/..%2Fusers%3Fx%3D1'])
    vi.unstubAllGlobals()
  })
})
