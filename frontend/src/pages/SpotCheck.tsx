import { useEffect, useMemo, useState } from 'react'
import { ArrowRight } from 'lucide-react'
import { useTransactions } from '../api/queries'
import type { Account, Category, Transaction } from '../api/types'
import { LoadError } from '../components/LoadError'
import { Money } from '../components/Money'
import { ui } from '../i18n'
import { accountName } from '../lib/accounts'
import { formatDayHeading, today } from '../lib/dates'
import { groupDays } from '../lib/days'
import { movementName } from '../lib/movements'
import { formatCents } from '../lib/money'
import { checkRows, checkSummary, lastMonth } from '../lib/spotCheck'
import { DateField } from '../components/DateField'

/** What a row reads: the merchant or description, and below it the
 * category, the split or the transfer. */
function rowText(t: Transaction, accounts: Account[], categories: Category[]) {
  const cat = categories.find((c) => c.id === t.category_id)?.name
  if (t.split_id && t.split) return { title: movementName(t.split, ui.tx.split), sub: ui.tx.splitInto(t.split.parts.length) }
  if (t.transfer) {
    const title = (
      <span className="tx-transfer">
        <span>{accountName(accounts, t.transfer.from_account_id)}</span>
        <ArrowRight />
        <span>{accountName(accounts, t.transfer.to_account_id)}</span>
      </span>
    )
    return { title, sub: t.leg === 'fee' ? ui.tx.fee : ui.tx.transfer }
  }
  const title = movementName(t, cat || ui.tx.uncategorised)
  return { title, sub: [...new Set([cat, t.description].filter((x): x is string => !!x && x !== title))].join(' · ') }
}

/** "Spunta i movimenti" (frame 49, issue #157): the account's movements in
 * a range, ticked one by one against a bank statement, so what is left
 * stands out. The ticks live only here: nothing is saved. */
export function SpotCheck({ account, accounts, categories, onDone }: { account: Account; accounts: Account[]; categories: Category[]; onDone: () => void }) {
  const [range, setRangeState] = useState(() => lastMonth(today()))
  const [ticked, setTicked] = useState<Set<string>>(new Set())
  const [onlyLeft, setOnlyLeft] = useState(false)
  const valid = range.from !== '' && range.to !== '' && range.from <= range.to
  const query = useTransactions({ account: account.id, from: range.from, to: range.to }, 200, valid)
  // Every movement of the range, page after page: the sums cover them all.
  useEffect(() => {
    if (query.hasNextPage && !query.isFetchingNextPage && !query.isFetchNextPageError) void query.fetchNextPage()
  }, [query.hasNextPage, query.isFetchingNextPage, query.isFetchNextPageError, query])
  const rows = useMemo(() => checkRows(query.data?.pages.flatMap((p) => p.items) ?? []), [query.data])
  const sum = checkSummary(rows, ticked)
  const setRange = (r: { from: string; to: string }) => {
    setRangeState(r)
    setTicked(new Set())
  }
  const toggle = (key: string) =>
    setTicked((s) => {
      const next = new Set(s)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })

  const shown = onlyLeft ? rows.filter((r) => !ticked.has(r.key)) : rows
  // The rows by day; a check shows no day totals.
  const days = groupDays(shown, true)
  const loading = query.isLoading || query.hasNextPage

  return (
    <div className="spot" data-unsaved={ticked.size > 0 || undefined}>
      <div className="card spot-bar">
        <span className="spot-range">
          <label htmlFor="spot-from" className="muted">{ui.accountPage.checkFrom}</label>
          <DateField id="spot-from" value={range.from} onChange={(d) => setRange({ ...range, from: d })} />
          <label htmlFor="spot-to" className="muted">{ui.accountPage.checkTo}</label>
          <DateField id="spot-to" value={range.to} onChange={(d) => setRange({ ...range, to: d })} />
        </span>
        <span className="spot-sep" />
        <span className="spot-stat">
          <small>{ui.accountPage.checkTicked}</small>
          <b className="num">{sum.ticked.count} · {formatCents(sum.ticked.total)}</b>
        </span>
        <span className="spot-stat left">
          <small>{ui.accountPage.checkLeft}</small>
          <b className="num">{sum.left.count} · {formatCents(sum.left.total)}</b>
        </span>
        <span className="spot-actions">
          <button type="button" className="btn" aria-pressed={onlyLeft} onClick={() => setOnlyLeft(!onlyLeft)}>
            {ui.accountPage.checkOnlyLeft}
          </button>
          <button type="button" className="btn dark" onClick={onDone}>
            {ui.accountPage.checkDone}
          </button>
        </span>
      </div>
      <p className="faint small spot-help">{ui.accountPage.checkHelp}</p>
      <div className="card tx-list">
        {query.isError ? (
          <LoadError error={query.error} />
        ) : (
          !loading && (rows.length === 0 ? <div className="empty">{ui.accountPage.checkNone}</div> : shown.length === 0 && <div className="empty">{ui.accountPage.checkAllFound}</div>)
        )}
        {days.map((d) => (
          <section key={d.date} className="tx-day">
            <header>
              <span>{formatDayHeading(d.date, Number(today().slice(0, 4)))}</span>
            </header>
            {d.items.map((r) => {
              const { title, sub } = rowText(r.tx, accounts, categories)
              const on = ticked.has(r.key)
              return (
                <label key={r.key} className={`tx spot-tx ${on ? 'done' : ''}`}>
                  <input type="checkbox" checked={on} onChange={() => toggle(r.key)} />
                  <span className="tx-main">
                    <b>
                      <span className="tx-title">{title}</span>
                    </b>
                    {sub && <small>{sub}</small>}
                  </span>
                  <span className="tx-amt strong">
                    <Money cents={r.amount} tone="income" />
                  </span>
                </label>
              )
            })}
          </section>
        ))}
      </div>
    </div>
  )
}
