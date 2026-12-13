import { describe, expect, it, vi } from 'vitest'
import source from '../public/push-sw.js?raw'

/** The worker's click handler, run against fake windows. */
async function click(url: unknown, windows: { url: string }[]) {
  const handlers: Record<string, (e: unknown) => void> = {}
  const opened: string[] = []
  const focused: string[] = []
  const navigated: string[] = []
  const clients = windows.map((w) => ({
    url: w.url,
    focus: vi.fn(async function (this: { url: string }) {
      focused.push(this.url)
      return this
    }),
    navigate: vi.fn(async (u: string) => navigated.push(u)),
  }))
  const self = {
    location: { origin: 'https://penny.example.org' },
    addEventListener: (type: string, fn: (e: unknown) => void) => (handlers[type] = fn),
    registration: { showNotification: async () => {} },
    clients: { matchAll: async () => clients, openWindow: async (u: string) => opened.push(u) },
  }
  new Function('self', source)(self)
  let done: Promise<unknown> = Promise.resolve()
  handlers.notificationclick!({ notification: { close: () => {}, data: { url } }, waitUntil: (p: Promise<unknown>) => (done = p) })
  await done
  return { opened, focused, navigated }
}

describe('a tap on a notification (issue #220)', () => {
  it('opens only Penny’s own pages', async () => {
    expect((await click('https://elsewhere.example.com/x', [])).opened).toEqual(['https://penny.example.org/'])
    expect((await click('//elsewhere.example.com/x', [])).opened).toEqual(['https://penny.example.org/'])
    expect((await click('javascript:alert(1)', [])).opened).toEqual(['https://penny.example.org/'])
    expect((await click('/ricorrenze', [])).opened).toEqual(['https://penny.example.org/ricorrenze'])
    expect((await click(undefined, [])).opened).toEqual(['https://penny.example.org/'])
  })
  it('brings forward a window already on that page, as it is', async () => {
    const r = await click('/ricorrenze', [{ url: 'https://penny.example.org/movimenti' }, { url: 'https://penny.example.org/ricorrenze?x=1' }])
    expect(r.focused).toEqual(['https://penny.example.org/ricorrenze?x=1'])
    expect(r.navigated).toEqual([])
    expect(r.opened).toEqual([])
  })
  it('opens a new window rather than leaving a page with an open form', async () => {
    const r = await click('/budget', [{ url: 'https://penny.example.org/movimenti' }])
    expect(r.navigated).toEqual([])
    expect(r.opened).toEqual(['https://penny.example.org/budget'])
  })
})
