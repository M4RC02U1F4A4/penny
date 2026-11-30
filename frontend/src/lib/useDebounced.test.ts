import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useDebounced } from './useDebounced'

afterEach(() => vi.useRealTimers())

describe('useDebounced', () => {
  it('gives the value only once it stops changing', () => {
    vi.useFakeTimers()
    const { result, rerender } = renderHook(({ v }) => useDebounced(v, 300), { initialProps: { v: '' } })
    rerender({ v: 'su' })
    act(() => vi.advanceTimersByTime(200))
    rerender({ v: 'super' })
    act(() => vi.advanceTimersByTime(200))
    expect(result.current).toBe('')
    act(() => vi.advanceTimersByTime(100))
    expect(result.current).toBe('super')
  })
})
