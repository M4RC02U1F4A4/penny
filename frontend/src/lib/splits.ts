// A payment split into several expenses (issue #140), as the panel edits it.
import { parseEuro } from './money'

export interface PartDraft {
  category: string
  amount: string
}

/** The parts as cents (positive), what is left to assign of the total
 * paid, and whether the split can be saved: at least two parts, each above
 * zero, adding up to the total. */
export function splitParts(total: number, parts: PartDraft[]): { cents: number[]; left: number; ok: boolean } {
  const cents = parts.map((p) => {
    const v = parseEuro(p.amount)
    return v === null ? NaN : Math.abs(v)
  })
  const assigned = cents.reduce((s, v) => s + (Number.isNaN(v) ? 0 : v), 0)
  const left = total - assigned
  const ok = parts.length >= 2 && cents.every((v) => !Number.isNaN(v) && v > 0) && left === 0
  return { cents: cents.map((v) => (Number.isNaN(v) ? 0 : v)), left, ok }
}
