import { act, renderHook } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { applyPrivate, hideWhenAway, loadPrivate, savePrivate, usePrivate } from './privacy'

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

describe('away from the app', () => {
  it('blurs the amounts while hidden and restores the choice on return', () => {
    let state: DocumentVisibilityState = 'visible'
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => state })
    hideWhenAway()
    const blurred = () => document.documentElement.classList.contains('private')
    state = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    expect(blurred()).toBe(true)
    expect(loadPrivate()).toBe(false)
    state = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    expect(blurred()).toBe(false)
    savePrivate(true)
    state = 'hidden'
    document.dispatchEvent(new Event('visibilitychange'))
    state = 'visible'
    document.dispatchEvent(new Event('visibilitychange'))
    expect(blurred()).toBe(true)
  })
})
