import { ApiError } from '../api/client'

/** Without a connection a request fails at once (issue #129). */
export const offline = (e: unknown) => e instanceof ApiError && e.code === 'offline'

/** Whether a query that failed `n` times asks again: up to three times, and
 * only what may go better. A refusal (4xx) will not: a closed session does
 * not reopen, what was deleted does not come back (issue #257). Without a
 * connection the queries ask again when it is back. */
export const shouldRetry = (n: number, e: unknown): boolean => n < 3 && !offline(e) && !(e instanceof ApiError && e.status >= 400 && e.status < 500)
