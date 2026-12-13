import type { ReactNode } from 'react'

/** A text as searches compare it: lower case, without accents, so "caffe"
 * finds "Caffè". */
export const fold = (s: string) => s.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()

/** Whether text holds query, ignoring case and accents. */
export function matches(text: string, query: string): boolean {
  return fold(text).includes(fold(query))
}

/** The text with the part the query matched marked. */
export function Highlight({ text, query }: { text: string; query: string }): ReactNode {
  const q = fold(query.trim())
  const at = q ? fold(text).indexOf(q) : -1
  if (at < 0) return text
  return (
    <>
      {text.slice(0, at)}
      <mark>{text.slice(at, at + q.length)}</mark>
      {text.slice(at + q.length)}
    </>
  )
}
