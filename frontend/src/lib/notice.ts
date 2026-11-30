// The error line of an action that has no form of its own to show it in (a
// delete, a toggle, a download): one at a time, until closed or replaced.
import { useSyncExternalStore } from 'react'
import { ApiError } from '../api/client'
import { errorText } from '../i18n/it'

export interface Notice {
  id: number
  text: string
}

let current: Notice | null = null
let timer: ReturnType<typeof setTimeout> | undefined
const listeners = new Set<() => void>()

function set(n: Notice | null) {
  current = n
  for (const l of listeners) l()
}

/** Shows the text of what went wrong; it goes away by itself after a while. */
export function showError(e: unknown): void {
  set({ id: (current?.id ?? 0) + 1, text: errorText(e instanceof ApiError ? e.code : undefined) })
  clearTimeout(timer)
  timer = setTimeout(dismissError, 8000)
}

export function dismissError(): void {
  clearTimeout(timer)
  set(null)
}

export function useNotice(): Notice | null {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => current,
  )
}
