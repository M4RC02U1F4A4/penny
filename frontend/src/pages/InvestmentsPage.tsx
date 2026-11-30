import { useState, type FormEvent } from 'react'
import { ArrowLeftRight, Scale } from 'lucide-react'
import { ApiError } from '../api/client'
import { useAccounts, useInvestments, useWrite, writes } from '../api/queries'
import type { Account, AccountReturn, YearReturn } from '../api/types'
import { Panel } from '../components/Shell'
import { BarChart } from '../components/charts/BarChart'
import { errorText, it } from '../i18n/it'
import { MONTHS, formatDayMonth, formatLong, today } from '../lib/dates'
import { formatBP, formatCents, parseEuro } from '../lib/money'
import { Page, useCustomPanel, useTransactionPanel } from './panels'
import '../styles/investments.css'

/** All accounts summed: amounts add up; a percentage only for the total. */
function combine(rs: AccountReturn[]): AccountReturn {
  const years = new Map<number, YearReturn>()
  for (const r of rs) {
    for (const y of r.years) {
      const cur = years.get(y.year)
      if (!cur) {
        years.set(y.year, { ...y, return_bp: rs.length === 1 ? y.return_bp : null })
        continue
      }
      cur.from = cur.from < y.from ? cur.from : y.from
      cur.start_value += y.start_value
      cur.net_paid_in += y.net_paid_in
      cur.end_value += y.end_value
      cur.gain += y.gain
      cur.fees += y.fees
      cur.last_valuation = !cur.last_valuation || (y.last_valuation && y.last_valuation > cur.last_valuation) ? y.last_valuation : cur.last_valuation
    }
  }
  const total = rs.reduce(
    (t, r) => ({
      net_paid_in: t.net_paid_in + r.total.net_paid_in,
      value: t.value + r.total.value,
      gain: t.gain + r.total.gain,
      fees: t.fees + r.total.fees,
      return_bp: null as number | null,
    }),
    { net_paid_in: 0, value: 0, gain: 0, fees: 0, return_bp: null as number | null },
  )
  total.return_bp = total.net_paid_in > 0 ? Math.round((total.gain / total.net_paid_in) * 10000) : null
  return { account_id: '', years: [...years.values()].sort((a, b) => a.year - b.year), total }
}

function sinceLabel(date: string): string {
  return `${MONTHS[Number(date.slice(5, 7)) - 1]!.slice(0, 3)} ${date.slice(0, 4)}`
}

function ValuationPanel({ account, onClose }: { account: Account; onClose: () => void }) {
  const [date, setDate] = useState(today())
  const [value, setValue] = useState('')
  const [error, setError] = useState<string | null>(null)
  const save = useWrite(writes.createValuation)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const cents = parseEuro(value)
    if (cents === null) return setError(it.fields.invalid!)
    save.mutate(
      { account: account.id, date, value: cents },
      { onSuccess: onClose, onError: (err) => setError(errorText(err instanceof ApiError ? err.code : undefined)) },
    )
  }
  return (
    <form className="panel-form" onSubmit={submit}>
      <Panel
        title={it.account.valueTitle}
        onClose={onClose}
        footer={
          <>
            <span />
            <button type="submit" className="btn dark" disabled={save.isPending}>
              {it.actions.save}
            </button>
          </>
        }
      >
        <div className="note-box">
          <b>{account.name}</b> — {it.account.valueHelp}
        </div>
        {error && <div className="form-error">{error}</div>}
        <div className="row2">
          <div className="field">
            <label htmlFor="v-value">{it.investments.value}</label>
            <input id="v-value" className="input num" inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} placeholder="0,00" autoFocus />
          </div>
          <div className="field">
            <label htmlFor="v-date">{it.form.date}</label>
            <input id="v-date" type="date" className="input" value={date} onChange={(e) => setDate(e.target.value)} />
          </div>
        </div>
      </Panel>
    </form>
  )
}

export function InvestmentsPage() {
  const accounts = (useAccounts(true).data ?? []).filter((a) => a.kind === 'investment')
  const visible = accounts.filter((a) => !a.archived)
  const data = useInvestments().data
  const [selected, setSelected] = useState<string>('')
  const current = selected || visible[0]?.id || ''
  const account = accounts.find((a) => a.id === current)
  const returns = data?.items ?? []
  const r = current === 'all' ? combine(returns.filter((x) => visible.some((a) => a.id === x.account_id))) : returns.find((x) => x.account_id === current)
  const todayDate = data?.today ?? today()
  const year = Number(todayDate.slice(0, 4))
  const thisYear = r?.years.find((y) => y.year === year)
  const first = r?.years[0]
  const panel = useCustomPanel()
  const openTx = useTransactionPanel()
  const cash = useAccounts().data?.find((a) => a.kind === 'cash')

  return (
    <Page
      title={it.nav.investments}
      actions={
        <>
          <button type="button" className="btn" disabled={!account || current === 'all'} onClick={() => account && panel.open(<ValuationPanel account={account} onClose={panel.close} />)}>
            <Scale />
            {it.investments.updateValue}
          </button>
          <button type="button" className="btn dark" onClick={() => openTx(null, { kind: 'transfer', account: cash?.id, to: current !== 'all' ? current : undefined })}>
            <ArrowLeftRight />
            {it.investments.newDeposit}
          </button>
        </>
      }
    >
      {accounts.length === 0 ? (
        <div className="card empty">{it.investments.none}</div>
      ) : (
        <>
          <div className="tabs" role="tablist">
            <button type="button" role="tab" aria-selected={current === 'all'} onClick={() => setSelected('all')}>
              {it.investments.allAccounts}
            </button>
            {visible.map((a) => (
              <button type="button" role="tab" key={a.id} aria-selected={current === a.id} onClick={() => setSelected(a.id)}>
                {a.name}
              </button>
            ))}
          </div>
          {r && (
            <>
              <div className="inv-cards">
                <div className="card">
                  <div className="lbl">{it.investments.currentValue}</div>
                  <div className="big num">{formatCents(r.total.value, { currency: true })}</div>
                  <div className="small muted">
                    {account?.last_valuation_date && current !== 'all' ? it.investments.valuationOf(formatLong(account.last_valuation_date)) : current === 'all' ? '' : it.investments.noValuation}
                  </div>
                </div>
                <div className="card">
                  <div className="lbl">{it.investments.paidIn}</div>
                  <div className="big num">{formatCents(r.total.net_paid_in, { currency: true })}</div>
                  <div className="small muted">{first && it.investments.paidInSince(sinceLabel(first.from))}</div>
                </div>
                <div className="card">
                  <div className="lbl">{it.investments.totalGain}</div>
                  <div className={`big num ${r.total.gain >= 0 ? 'up' : 'down'}`}>{formatCents(r.total.gain, { sign: true, currency: true })}</div>
                  <div className="small muted">
                    <span className={r.total.gain >= 0 ? 'up' : 'down'}>{formatBP(r.total.return_bp, { sign: true })}</span> {it.investments.onPaidIn}
                  </div>
                </div>
                <div className="card fees">
                  <div className="lbl">{it.investments.fees}</div>
                  <div className="big num">{formatCents(thisYear?.fees ?? 0, { currency: true })}</div>
                  <div className="small">
                    {it.investments.feesDetail(year, formatCents(r.total.fees), Number(first?.from.slice(0, 4) ?? year))}
                    <br />
                    {it.investments.feesNote}
                  </div>
                </div>
                <div className="card">
                  <div className="lbl">{it.investments.thisYear}</div>
                  <div className={`big num ${(thisYear?.gain ?? 0) >= 0 ? 'up' : 'down'}`}>{formatCents(thisYear?.gain ?? 0, { sign: true, currency: true })}</div>
                  <div className="small muted">
                    <span className="up">{formatBP(thisYear?.return_bp, { sign: true })}</span> {it.investments.onAverage(year)}
                  </div>
                </div>
              </div>
              <div className="inv-grid">
                <div className="card">
                  <div className="card-hd">
                    <h2>{it.investments.byYear}</h2>
                    <span className="link">{it.investments.euroGained}</span>
                  </div>
                  <BarChart
                    bars={r.years.map((y) => ({
                      label: String(y.year),
                      sub: y.year === year ? it.investments.toDate : y.from.slice(5) !== '01-01' ? it.investments.sinceMonth(MONTHS[Number(y.from.slice(5, 7)) - 1]!) : undefined,
                      value: y.gain,
                      partial: y.year === year,
                    }))}
                  />
                </div>
                <div className="card">
                  <div className="card-hd">
                    <h2>{it.investments.detail}</h2>
                    <span className="link">{it.investments.formula}</span>
                  </div>
                  <table className="inv-table">
                    <thead>
                      <tr>
                        <th>{it.investments.cols.year}</th>
                        <th>{it.investments.cols.start}</th>
                        <th>{it.investments.cols.paid}</th>
                        <th>{it.investments.cols.end}</th>
                        <th>{it.investments.cols.gain}</th>
                        <th>{it.investments.cols.ret}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {[...r.years].reverse().map((y) => (
                        <tr key={y.year}>
                          <td>
                            {y.year}
                            {y.year === year && y.last_valuation && <small>{it.investments.upTo(formatDayMonth(y.last_valuation))}</small>}
                            {y.year !== year && y.from.slice(5) !== '01-01' && <small>{it.investments.since(formatDayMonth(y.from))}</small>}
                          </td>
                          <td className="num">{formatCents(y.start_value)}</td>
                          <td className="num">{formatCents(y.net_paid_in, { sign: true })}</td>
                          <td className="num">{formatCents(y.end_value)}</td>
                          <td className={`num strong ${y.gain >= 0 ? 'up' : 'down'}`}>{formatCents(y.gain, { sign: true })}</td>
                          <td>
                            <span className={`ret ${y.gain < 0 ? 'neg' : ''}`}>{formatBP(y.return_bp, { sign: true })}</span>
                          </td>
                        </tr>
                      ))}
                      <tr className="total">
                        <td>{it.investments.total}</td>
                        <td />
                        <td className="num">{formatCents(r.total.net_paid_in, { sign: true })}</td>
                        <td className="num">{formatCents(r.total.value)}</td>
                        <td className={`num ${r.total.gain >= 0 ? 'up' : 'down'}`}>{formatCents(r.total.gain, { sign: true })}</td>
                        <td>
                          <span className="ret">{formatBP(r.total.return_bp, { sign: true })}</span>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                  <p className="footnote">{it.investments.footnote}</p>
                </div>
              </div>
            </>
          )}
        </>
      )}
    </Page>
  )
}
