import type { ReactNode } from 'react'
import { ArrowRight } from 'lucide-react'
import type { Account, Series } from '../api/types'
import { ui } from '../i18n'
import { accountName } from './accounts'

/** A series' name: a transfer's two accounts around an arrow icon, any
 * other series its description, or "uncategorised" without one. plain gives
 * one line of text instead, for a row that cuts it with an ellipsis
 * (Panoramica): the arrow is a character and an empty description stays
 * empty. */
export function seriesTitle(s: Series, accounts: Account[], plain = false): ReactNode {
  if (s.kind === 'transfer') {
    const from = accountName(accounts, s.account_id)
    const to = accountName(accounts, s.to_account_id)
    if (plain) return `${from} → ${to}`
    return (
      <span className="rc-transfer">
        {from}
        <ArrowRight />
        {to}
      </span>
    )
  }
  if (plain) return s.description
  return s.description || ui.tx.uncategorised
}
