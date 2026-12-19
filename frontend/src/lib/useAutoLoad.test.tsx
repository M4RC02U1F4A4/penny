import { render } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useAutoLoad } from './useAutoLoad'

type Seen = (entries: { isIntersecting: boolean }[]) => void
let seen: Seen | null = null
const disconnect = vi.fn()

class FakeObserver {
  constructor(cb: Seen) {
    seen = cb
  }
  observe() {}
  disconnect = disconnect
}

function Probe({ on, load }: { on: boolean; load: () => void }) {
  const ref = useAutoLoad<HTMLDivElement>(on, load)
  return <div ref={ref} />
}

afterEach(() => {
  vi.unstubAllGlobals()
  seen = null
  disconnect.mockClear()
})

describe('useAutoLoad', () => {
  it('loads when the end of the list comes into view (issue #240)', () => {
    vi.stubGlobal('IntersectionObserver', FakeObserver)
    const load = vi.fn()
    render(<Probe on load={load} />)
    seen!([{ isIntersecting: false }])
    expect(load).not.toHaveBeenCalled()
    seen!([{ isIntersecting: true }])
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('watches nothing while off', () => {
    vi.stubGlobal('IntersectionObserver', FakeObserver)
    render(<Probe on={false} load={vi.fn()} />)
    expect(seen).toBeNull()
  })

  it('stops watching when turned off', () => {
    vi.stubGlobal('IntersectionObserver', FakeObserver)
    const { rerender } = render(<Probe on load={vi.fn()} />)
    rerender(<Probe on={false} load={vi.fn()} />)
    expect(disconnect).toHaveBeenCalled()
  })

  it('leaves the button alone where there is no IntersectionObserver', () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    expect(() => render(<Probe on load={vi.fn()} />)).not.toThrow()
  })
})
