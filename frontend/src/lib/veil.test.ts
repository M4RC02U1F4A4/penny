import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AWAY_MS, SHOWN_MS, createVeil, useNetWorthVeil, veil } from './veil'
import { savePrivate } from './privacy'

describe('the net worth veil', () => {
  let t = 0
  const now = () => t
  beforeEach(() => {
    t = 1_000_000
    vi.useFakeTimers()
  })
  afterEach(() => vi.useRealTimers())

  it('starts veiled and shows on request', () => {
    const v = createVeil(now)
    expect(v.veiled()).toBe(true)
    v.show()
    expect(v.veiled()).toBe(false)
    v.hide()
    expect(v.veiled()).toBe(true)
  })

  it('veils itself again 30 seconds after being shown', () => {
    const v = createVeil(now)
    v.show()
    vi.advanceTimersByTime(SHOWN_MS - 1)
    expect(v.veiled()).toBe(false)
    vi.advanceTimersByTime(1)
    expect(v.veiled()).toBe(true)
  })

  it('veils on return when the 30 seconds ran out while the app was suspended', () => {
    const v = createVeil(now)
    v.show()
    v.away()
    t += SHOWN_MS + 1
    v.back()
    expect(v.veiled()).toBe(true)
  })

  it('veils on return after more than 2 minutes away, even if shown while away', () => {
    const v = createVeil(now)
    v.show()
    v.away()
    t += AWAY_MS + 1
    v.show() // a stray show while away must not survive the return
    v.back()
    expect(v.veiled()).toBe(true)
  })

  it('stays shown after a short trip away within the 30 seconds', () => {
    const v = createVeil(now)
    v.show()
    v.away()
    t += 5_000
    v.back()
    expect(v.veiled()).toBe(false)
  })

  it('tells its subscribers', () => {
    const v = createVeil(now)
    const seen: boolean[] = []
    v.subscribe(() => seen.push(v.veiled()))
    v.show()
    v.hide()
    expect(seen).toEqual([false, true])
  })
})

describe('useNetWorthVeil', () => {
  const media = (standalone: boolean, phone: boolean) =>
    vi.stubGlobal('matchMedia', (q: string) => ({
      matches: q.includes('standalone') ? standalone : phone,
      media: q,
      addEventListener: () => {},
      removeEventListener: () => {},
    }))
  afterEach(() => {
    vi.unstubAllGlobals()
    savePrivate(false)
    veil.hide()
  })

  it('applies in the installed app at phone width, veiled until shown', () => {
    media(true, true)
    const { result } = renderHook(() => useNetWorthVeil())
    expect(result.current.active).toBe(true)
    expect(result.current.veiled).toBe(true)
    act(() => result.current.toggle())
    expect(result.current.veiled).toBe(false)
    act(() => result.current.toggle())
    expect(result.current.veiled).toBe(true)
  })

  it('does not apply in a browser tab', () => {
    media(false, true)
    const { result } = renderHook(() => useNetWorthVeil())
    expect(result.current.active).toBe(false)
    expect(result.current.veiled).toBe(false)
  })

  it('does not apply on a wide screen', () => {
    media(true, false)
    const { result } = renderHook(() => useNetWorthVeil())
    expect(result.current.active).toBe(false)
  })

  it('leaves it to the header eye when every amount is hidden', () => {
    media(true, true)
    savePrivate(true)
    const { result } = renderHook(() => useNetWorthVeil())
    expect(result.current.active).toBe(false)
  })
})
