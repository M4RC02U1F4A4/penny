// The movements a filter selects as a CSV (issue #233): built from the
// public list endpoint, as a script would.

import { get, qs } from '../../api/client'
import type { TransactionFilter } from '../../api/queries'
import type { Account, Category, Transaction, TransactionPage } from '../../api/types'
import { ui } from '../../i18n'
import { inText } from '../../lib/dates'
import { accountName } from '../../lib/accounts'
import { csvAmount, toCSV } from '../../lib/csv'

/** Every movement the filter selects, page after page, not only the pages
 * the list has loaded. */
export async function allMovements(f: TransactionFilter): Promise<Transaction[]> {
  const out: Transaction[] = []
  let cursor = ''
  for (;;) {
    const page = await get<TransactionPage>('/transactions' + qs({ ...f, limit: 200, cursor }))
    out.push(...page.items)
    if (!page.next_cursor) return out
    cursor = page.next_cursor
  }
}

/** One row per movement as the server lists it, oldest day first, a fee
 * right under its transfer as in the list. A transfer
 * is one row from → to, and its fee a row of its own; on one account's
 * list (asLeg) the transfer's amount is that account's leg, with its sign. */
export function movementsCSV(items: Transaction[], accounts: Account[], categories: Category[], asLeg: boolean): string {
  const byId = new Map(categories.map((c) => [c.id, c]))
  const byDay = [...items].sort((a, b) => (a.date < b.date ? -1 : a.date > b.date ? 1 : 0))
  const underTransfer = (t: Transaction) => t.leg === 'fee' && byDay.some((o) => o.transfer_id === t.transfer_id && o.leg !== 'fee')
  const ordered = byDay.flatMap((t) =>
    underTransfer(t) ? [] : [t, ...(t.transfer_id && t.leg !== 'fee' ? byDay.filter((f) => f.leg === 'fee' && f.transfer_id === t.transfer_id) : [])],
  )
  const rows = ordered.map((t) => {
    const c = t.category_id ? byId.get(t.category_id) : undefined
    const parent = c?.parent_id ? byId.get(c.parent_id) : undefined
    const [top, sub] = !c ? ['', ''] : parent ? [parent.name, c.name] : [c.name, '']
    const tr = t.leg !== 'fee' ? t.transfer : undefined
    let type = t.leg === 'fee' ? ui.tx.fee : t.kind === 'transfer' ? ui.form.transfer : t.kind === 'income' ? ui.form.income : ui.form.expense
    if (t.draft) type += ` (${inText(ui.tx.draft)})`
    return [
      t.date,
      type,
      accountName(accounts, tr ? tr.from_account_id : t.account_id),
      tr ? accountName(accounts, tr.to_account_id) : '',
      top,
      sub,
      t.merchant_name ?? '',
      t.description,
      tr ? tr.note : t.note,
      csvAmount(tr && !asLeg ? tr.amount : t.amount),
    ]
  })
  return toCSV([ui.tx.csvHeader, ...rows])
}
