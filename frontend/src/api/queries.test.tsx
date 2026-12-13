import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { useWrite } from './queries'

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
