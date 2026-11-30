import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { applyPrivate, loadPrivate, savePrivate, usePrivate } from './privacy'

afterEach(() => savePrivate(false))

describe('privacy', () => {
  it('remembers the choice and marks the document', () => {
    expect(loadPrivate()).toBe(false)
    savePrivate(true)
    expect(loadPrivate()).toBe(true)
    expect(document.documentElement.classList.contains('private')).toBe(true)
    applyPrivate(false)
    expect(document.documentElement.classList.contains('private')).toBe(false)
  })
  it('tells the components that read it', () => {
    const { result } = renderHook(() => usePrivate())
    expect(result.current).toBe(false)
    act(() => savePrivate(true))
    expect(result.current).toBe(true)
  })
})
