import { act, renderHook } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import type { TouchEvent } from 'react'
import { useSwipeDown } from './PhoneNav'

const touch = (y: number, target: Element, currentTarget: Element) =>
  ({ touches: [{ clientY: y }], target, currentTarget }) as unknown as TouchEvent<HTMLElement>

describe('dragging a panel down to close it (issue #162)', () => {
  const panel = document.createElement('section')
  const body = document.createElement('div')
  const label = document.createElement('span')
  const field = document.createElement('input')
  panel.append(body)
  body.append(label, field)

  it('closes past the threshold while its body is at the top', () => {
    const onClose = vi.fn()
    const { result } = renderHook(() => useSwipeDown(onClose, { current: body }))
    act(() => result.current.onTouchStart(touch(100, label, panel)))
    act(() => result.current.onTouchMove(touch(260, label, panel)))
    act(() => result.current.onTouchEnd())
    expect(onClose).toHaveBeenCalledOnce()
  })
  it('scrolls the body first, and springs back short of the threshold', () => {
    const onClose = vi.fn()
    const { result } = renderHook(() => useSwipeDown(onClose, { current: body }))
    Object.defineProperty(body, 'scrollTop', { value: 40, configurable: true })
    act(() => result.current.onTouchStart(touch(100, label, panel)))
    act(() => result.current.onTouchMove(touch(300, label, panel)))
    act(() => result.current.onTouchEnd())
    Object.defineProperty(body, 'scrollTop', { value: 0, configurable: true })
    act(() => result.current.onTouchStart(touch(100, label, panel)))
    act(() => result.current.onTouchMove(touch(140, label, panel)))
    act(() => result.current.onTouchEnd())
    expect(onClose).not.toHaveBeenCalled()
  })
  it('does not start on a field, where a drag selects or scrolls text', () => {
    const onClose = vi.fn()
    const { result } = renderHook(() => useSwipeDown(onClose, { current: body }))
    act(() => result.current.onTouchStart(touch(100, field, panel)))
    act(() => result.current.onTouchMove(touch(300, field, panel)))
    act(() => result.current.onTouchEnd())
    expect(onClose).not.toHaveBeenCalled()
  })
})
