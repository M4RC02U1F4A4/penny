import { afterEach, describe, expect, it, vi } from 'vitest'
import { announce, makeUserTracker, onSession, type SessionEvent } from './session'

/** BroadcastChannel as the browser has it: a message reaches every other
 * channel of the same name, never the one that sent it. */
class FakeChannel {
  static open: FakeChannel[] = []
  onmessage: ((e: MessageEvent) => void) | null = null
  closed = false
  constructor(public name: string) {
    FakeChannel.open.push(this)
  }
  postMessage(data: unknown) {
    for (const c of FakeChannel.open) if (c !== this && c.name === this.name && !c.closed) c.onmessage?.({ data } as MessageEvent)
  }
  close() {
    this.closed = true
    FakeChannel.open = FakeChannel.open.filter((c) => c !== this)
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
  FakeChannel.open = []
})

describe('tabs tell each other (issue #218)', () => {
  it('hears a sign-out and a sign-in announced by another tab', () => {
    vi.stubGlobal('BroadcastChannel', FakeChannel)
    const heard: SessionEvent[] = []
    const stop = onSession((e) => heard.push(e))
    announce('signed-out')
    announce('signed-in')
    expect(heard).toEqual(['signed-out', 'signed-in'])
    stop()
    announce('signed-out')
    expect(heard).toHaveLength(2)
    expect(FakeChannel.open).toHaveLength(0)
  })
  it('ignores anything else on the channel', () => {
    vi.stubGlobal('BroadcastChannel', FakeChannel)
    const heard: SessionEvent[] = []
    onSession((e) => heard.push(e))
    new FakeChannel('penny-session').postMessage({ type: 'constructor' })
    new FakeChannel('penny-session').postMessage('hello')
    expect(heard).toEqual([])
  })
  it('does nothing in a browser without BroadcastChannel', () => {
    vi.stubGlobal('BroadcastChannel', undefined)
    const stop = onSession(() => {
      throw new Error('never')
    })
    expect(() => announce('signed-out')).not.toThrow()
    stop()
  })
})

describe('the user a tab shows (issue #218)', () => {
  it('says when /me answers a different user than before', () => {
    const changed = makeUserTracker()
    expect(changed('alice')).toBe(false)
    expect(changed('alice')).toBe(false)
    expect(changed('bob')).toBe(true)
    expect(changed('bob')).toBe(false)
    expect(changed('alice')).toBe(true)
  })
})
