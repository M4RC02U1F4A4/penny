import { describe, expect, it } from 'vitest'
import { ApiError } from '../api/client'
import { shouldRetry } from './retry'

describe('shouldRetry', () => {
  it('asks again only what may go better (issue #257)', () => {
    expect(shouldRetry(0, new ApiError(500, 'internal', ''))).toBe(true)
    expect(shouldRetry(2, new ApiError(0, 'network', ''))).toBe(true)
    expect(shouldRetry(3, new ApiError(500, 'internal', ''))).toBe(false)
    for (const e of [new ApiError(404, 'not_found', ''), new ApiError(401, 'unauthorized', ''), new ApiError(422, 'validation_failed', ''), new ApiError(0, 'offline', '')])
      expect(shouldRetry(0, e)).toBe(false)
  })
})
