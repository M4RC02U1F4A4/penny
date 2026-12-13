import { ui } from '../i18n'

/** What a movement, split or expense is called in a list: its merchant,
 * else its description, else fallback ("uncategorised" unless given). */
export function movementName(t: { merchant_name: string | null; description: string }, fallback: string = ui.tx.uncategorised): string {
  return t.merchant_name || t.description || fallback
}
