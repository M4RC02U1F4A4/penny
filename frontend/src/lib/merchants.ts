// A new movement's category from its merchant (issue #155).

/** The category to show once a merchant is named: the one already chosen,
 * else the merchant's last one (GET /merchants), when it is an ordinary
 * category that still exists; else none. `filled` is the category this put
 * there for the name typed so far: it is not a choice, and goes with that
 * name («Bar» on the way to «Bar Centrale», issue #246). */
export function categoryFromMerchant(
  name: string,
  current: string,
  merchants: { name: string; last_category_id: string | null }[],
  categories: { id: string; system_key?: string | null }[],
  filled = '',
): string {
  if (current && current !== filled) return current
  const key = name.trim().toLowerCase()
  const last = merchants.find((m) => m.name.toLowerCase() === key)?.last_category_id
  return last && categories.some((c) => c.id === last && !c.system_key) ? last : ''
}
