import { formatCents } from '../lib/money'

/** An amount: red when negative unless plain; a movement's amount
 * ("income" tone) is also green when positive. */
export function Money({ cents, sign, currency, tone = 'auto', className = '' }: {
  cents: number
  sign?: boolean
  currency?: boolean
  tone?: 'auto' | 'plain' | 'income'
  className?: string
}) {
  let cls = 'num'
  if (tone !== 'plain' && cents < 0) cls += ' down'
  if (tone === 'income' && cents > 0) cls += ' up'
  return <span className={`${cls} ${className}`.trim()}>{formatCents(cents, { sign, currency })}</span>
}
