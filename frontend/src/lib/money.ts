// Money is an integer number of cents everywhere. These functions are the
// only place it becomes text, in the style of the interface's language
// (ui.format, issue #154): 1.234,56 in Italian, with a true minus sign
// (U+2212).

import { ui } from '../i18n'

const MINUS = '−'

export interface FormatOptions {
  /** Show "+" before positive amounts. */
  sign?: boolean
  /** Add the euro sign where the language puts it: " €" after, with a
   * no-break space so it never wraps alone, or "€" before. */
  currency?: boolean
}

function group(n: bigint): string {
  const s = n.toString()
  let out = ''
  for (let i = 0; i < s.length; i++) {
    if (i > 0 && (s.length - i) % 3 === 0) out += ui.format.group
    out += s[i]
  }
  return out
}

export function formatCents(cents: number, opts: FormatOptions = {}): string {
  const negative = cents < 0
  const abs = BigInt(Math.abs(Math.trunc(cents)))
  const text = `${group(abs / 100n)}${ui.format.decimal}${(abs % 100n).toString().padStart(2, '0')}`
  const sign = negative ? MINUS : opts.sign && cents > 0 ? '+' : ''
  if (!opts.currency) return sign + text
  return ui.format.currencyBefore ? `${sign}€${text}` : `${sign}${text}\u00a0€`
}

/** An amount that may not have arrived: a dash, never a zero. */
export function formatMaybe(cents: number | null | undefined, opts: FormatOptions = {}): string {
  return cents === null || cents === undefined ? '—' : formatCents(cents, opts)
}

/**
 * Reads what a person types as an amount in euro: "1.234,5", "12", "-3,20",
 * "12.50", "12.5" (with no comma, a single dot followed by one or two digits
 * is a decimal point; followed by three it groups thousands). Returns cents,
 * or null when it is not an amount.
 */
export function parseEuro(input: string): number | null {
  let s = input.trim().replace(/\s|€/g, '').replace(MINUS, '-')
  // A language with a decimal point (1,234.56) reads like the Italian one
  // with the two marks swapped.
  if (ui.format.decimal === '.') s = s.replace(/[.,]/g, (c) => (c === '.' ? ',' : '.'))
  if (s === '') return null
  let negative = false
  if (s.startsWith('-')) {
    negative = true
    s = s.slice(1)
  } else if (s.startsWith('+')) {
    s = s.slice(1)
  }
  let whole: string
  let frac = ''
  if (s.includes(',')) {
    const parts = s.split(',')
    if (parts.length !== 2) return null
    whole = parts[0]!.replace(/\./g, '')
    frac = parts[1]!
    if (!/^\d{1,3}(\.\d{3})*$|^\d+$/.test(parts[0]!)) return null
  } else if (/^\d+\.\d{1,2}$/.test(s)) {
    ;[whole, frac] = s.split('.') as [string, string]
  } else {
    if (!/^\d{1,3}(\.\d{3})*$|^\d+$/.test(s)) return null
    whole = s.replace(/\./g, '')
  }
  if (!/^\d+$/.test(whole) || !/^\d{0,2}$/.test(frac)) return null
  const cents = Number(whole) * 100 + Number(frac.padEnd(2, '0'))
  if (!Number.isSafeInteger(cents)) return null
  return negative ? -cents : cents
}

/** A percentage in basis points as text: 476 → "4,8%" in Italian. */
export function formatBP(bp: number | null | undefined, opts: { sign?: boolean } = {}): string {
  if (bp === null || bp === undefined) return '—'
  const v = Math.abs(bp) / 100
  const text = v.toLocaleString(ui.format.locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
  const sign = bp < 0 ? MINUS : opts.sign && bp > 0 ? '+' : ''
  return `${sign}${text}%`
}
