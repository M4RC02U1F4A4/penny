import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, qs, toApiError } from './client'

afterEach(() => vi.restoreAllMocks())

describe('api', () => {
  it('turns a problem into an ApiError', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ status: 422, code: 'validation_failed', detail: 'x', errors: [{ field: 'amount', code: 'zero' }] }), { status: 422 }),
    )
    const err = (await api('POST', '/transactions', {}).catch((e: unknown) => e)) as ApiError
    expect(err).toBeInstanceOf(ApiError)
    expect(err.code).toBe('validation_failed')
    expect(err.fieldCode('amount')).toBe('zero')
  })
  it('sends JSON and reads 204', async () => {
    const f = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(null, { status: 204 }))
    await api('DELETE', '/transactions/1')
    expect(f.mock.calls[0]![0]).toBe('/api/v1/transactions/1')
  })
  it('builds query strings without empty values', () => {
    expect(qs({ a: 1, b: '', c: undefined, d: 'x y' })).toBe('?a=1&d=x+y')
  })
})

describe('toApiError', () => {
  it('keeps an ApiError as it is', () => {
    const e = new ApiError(409, 'name_taken', 'taken')
    expect(toApiError(e)).toBe(e)
  })
  it('turns anything else into the general error', () => {
    for (const x of [new Error('boom'), 'boom', undefined]) {
      const e = toApiError(x)
      expect(e).toBeInstanceOf(ApiError)
      expect([e.status, e.code, e.fields]).toEqual([0, 'fallback', []])
    }
  })
})
