// The only way the interface talks to the server: JSON over /api/v1 with
// the session cookie. Errors are problem+json with a stable code.

export const API = '/api/v1'

export interface FieldError {
  field: string
  code: string
  line?: number
}

export class ApiError extends Error {
  status: number
  code: string
  fields: FieldError[]
  constructor(status: number, code: string, detail: string, fields: FieldError[] = []) {
    super(detail || code)
    this.status = status
    this.code = code
    this.fields = fields
  }
  fieldCode(name: string): string | undefined {
    return this.fields.find((f) => f.field === name)?.code
  }
}

/** Any error as an ApiError, for a form to show: what is not one becomes
 * the general error (code fallback). */
export function toApiError(e: unknown): ApiError {
  return e instanceof ApiError ? e : new ApiError(0, 'fallback', '')
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, credentials: 'same-origin', headers: {} }
  if (body !== undefined) {
    init.body = JSON.stringify(body)
    ;(init.headers as Record<string, string>)['Content-Type'] = 'application/json'
  }
  let res: Response
  try {
    res = await fetch(API + path, init)
  } catch {
    // No answer at all: the device has no connection, or the server is down.
    throw navigator.onLine ? new ApiError(0, 'network', 'network error') : new ApiError(0, 'offline', 'offline')
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: unknown = undefined
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = undefined
    }
  }
  if (!res.ok) {
    const p = (data ?? {}) as { code?: string; detail?: string; errors?: FieldError[] }
    throw new ApiError(res.status, p.code ?? 'internal', p.detail ?? '', p.errors ?? [])
  }
  return data as T
}

export const get = <T>(path: string) => api<T>('GET', path)
export const post = <T>(path: string, body?: unknown) => api<T>('POST', path, body ?? {})
export const patch = <T>(path: string, body: unknown) => api<T>('PATCH', path, body)
export const del = (path: string) => api<void>('DELETE', path)

export function qs(params: Record<string, string | number | boolean | null | undefined>): string {
  const u = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') u.set(k, String(v))
  }
  const s = u.toString()
  return s ? '?' + s : ''
}
