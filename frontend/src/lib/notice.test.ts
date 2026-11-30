import { createElement, type ReactNode } from 'react'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import { useWrite } from '../api/queries'
import { dismissError, useNotice } from './notice'

afterEach(() => act(() => dismissError()))

function wrapper({ children }: { children: ReactNode }) {
  return createElement(QueryClientProvider, { client: new QueryClient() }, children)
}

const fail = () => Promise.reject(new ApiError(409, 'name_taken', ''))

describe('useWrite error notice', () => {
  it('shows the error of a call that does not handle it', async () => {
    const { result } = renderHook(() => ({ write: useWrite(fail), notice: useNotice() }), { wrapper })
    act(() => result.current.write.mutate(undefined))
    await waitFor(() => expect(result.current.notice?.text).toBe('Esiste già un elemento con questo nome.'))
  })
  it('leaves the error to a call that handles it', async () => {
    let seen: unknown = null
    const { result } = renderHook(() => ({ write: useWrite(fail), notice: useNotice() }), { wrapper })
    act(() => result.current.write.mutate(undefined, { onError: (e) => (seen = e) }))
    await waitFor(() => expect(seen).toBeInstanceOf(ApiError))
    expect(result.current.notice).toBeNull()
  })
})
