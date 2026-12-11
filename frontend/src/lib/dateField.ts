// A date as a person types it, day first (issue #206), whatever the
// browser's locale: the dates of the API are YYYY-MM-DD.

/** `iso` (YYYY-MM-DD) as day, month and year joined by `sep`. */
export function dayFirst(iso: string, sep: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso)
  return m ? `${m[3]}${sep}${m[2]}${sep}${m[1]}` : ''
}

/** The date a person typed, day first, as YYYY-MM-DD; null when it is
 * incomplete or does not exist. A two-digit year is this century. */
export function readDate(text: string): string | null {
  const t = text.trim()
  const m = /^(\d{1,2})[./\-\s](\d{1,2})[./\-\s](\d{4}|\d{2})$/.exec(t) ?? /^(\d{2})(\d{2})(\d{4})$/.exec(t)
  if (!m) return null
  const day = Number(m[1])
  const month = Number(m[2])
  const y = m[3] ?? ''
  const year = y.length === 2 ? 2000 + Number(y) : Number(y)
  const d = new Date(Date.UTC(year, month - 1, day))
  if (d.getUTCFullYear() !== year || d.getUTCMonth() !== month - 1 || d.getUTCDate() !== day) return null
  return `${String(year).padStart(4, '0')}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`
}

/** The field's text after a change from `prev` to `next`: the separators
 * come in by themselves after the day and the month, in the language's
 * `sep`. Deleting is left alone. */
export function typeDate(prev: string, next: string, sep: string): string {
  if (next.length < prev.length) return next
  if (/^\d{8}$/.test(next)) return `${next.slice(0, 2)}${sep}${next.slice(2, 4)}${sep}${next.slice(4)}`
  const t = next.replace(/[./\-\s]/g, sep)
  if (t.endsWith(sep + sep)) return t.slice(0, -1)
  const s = sep === '.' ? '\\.' : sep
  if (/^\d{2}$/.test(t) || new RegExp(`^\\d{1,2}${s}\\d{2}$`).test(t)) return t + sep
  return t
}
