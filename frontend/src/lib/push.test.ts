import { describe, expect, it, vi } from 'vitest'
import { deviceLabel, forgetDevice, keyBytes } from './push'

describe('push (issue #156)', () => {
  it('names a device by its browser and system', () => {
    expect(deviceLabel('Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36')).toEqual(['Chrome', 'Android'])
    expect(deviceLabel('Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1')).toEqual(['Safari', 'iPhone'])
    expect(deviceLabel('Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0')).toEqual(['Firefox', 'Windows'])
    expect(deviceLabel('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36 Edg/131.0')).toEqual(['Edge', 'Mac'])
  })
  it('reads the server key as bytes', () => {
    expect(Array.from(keyBytes('AQID_w'))).toEqual([1, 2, 3, 255])
  })
})

describe('forgetting this browser when signing out (issue #218)', () => {
  const sub = (unsubscribe: () => Promise<boolean>) => ({ endpoint: 'https://push.example.org/abc', unsubscribe }) as unknown as PushSubscription

  it('removes the device on the server, then in the browser', async () => {
    const calls: string[] = []
    const s = sub(async () => (calls.push('unsubscribe'), true))
    await forgetDevice(s, {
      list: async () => (calls.push('list'), [{ id: 'd1', endpoint: 'https://push.example.org/other' }, { id: 'd2', endpoint: s.endpoint }]),
      remove: async (id) => void calls.push(`remove ${id}`),
    }, 50)
    expect(calls).toEqual(['list', 'remove d2', 'unsubscribe'])
  })
  it('still unsubscribes in the browser when the server fails', async () => {
    const unsubscribe = vi.fn(async () => true)
    await forgetDevice(sub(unsubscribe), { list: async () => Promise.reject(new Error('offline')), remove: async () => {} }, 50)
    expect(unsubscribe).toHaveBeenCalled()
  })
  it('does not wait for a server that never answers', async () => {
    const unsubscribe = vi.fn(async () => true)
    const start = Date.now()
    await forgetDevice(sub(unsubscribe), { list: () => new Promise(() => {}), remove: async () => {} }, 30)
    expect(Date.now() - start).toBeLessThan(500)
    expect(unsubscribe).toHaveBeenCalled()
  })
  it('only unsubscribes in the browser when the session is over', async () => {
    const unsubscribe = vi.fn(async () => true)
    await forgetDevice(sub(unsubscribe), null, 50)
    expect(unsubscribe).toHaveBeenCalled()
  })
  it('never throws, nor waits for a browser that never answers', async () => {
    await expect(forgetDevice(sub(() => new Promise(() => {})), null, 30)).resolves.toBeUndefined()
    await expect(forgetDevice(sub(async () => Promise.reject(new Error('no'))), null, 30)).resolves.toBeUndefined()
  })
})
