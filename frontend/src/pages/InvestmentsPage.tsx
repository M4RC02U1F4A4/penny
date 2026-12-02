import { useState } from 'react'
import { ArrowLeftRight, Scale } from 'lucide-react'
import { useAccounts, useInvestments, useNetWorth } from '../api/queries'
import type { Account } from '../api/types'
import { LineChart } from '../components/charts/LineChart'
import { axisLabels } from '../components/ChartRange'
import { BarChart } from '../components/charts/BarChart'
import { LoadError } from '../components/LoadError'
import { ui } from '../i18n'
import { formatDayMonth, monthName, formatLong, shortMonth, today } from '../lib/dates'
import { formatBP, formatCents } from '../lib/money'
import { Page, useTransactionPanel } from './panels'
import { ValuationDialog } from './ValuationDialog'
import '../styles/investments.css'

/** The value over time on the dark block (issue #172): one account's
 * value with its valuations marked, or the invested part of the net worth
 * for every account, from the first year of returns to today. */
function ValueOverTime({ account, from, to }: { account?: Account; from: string; to: string }) {
  const q = useNetWorth({ from, to }, account?.id)
  const points = (q.data ?? []).map((p) => (account ? p : { ...p, value: p.investment }))
  const last = account?.last_valuation_date
  return (
    <div className="card nw hero inv-time">
      <div className="nw-hd">
        <div className="lbl">{ui.investments.valueOverTime}</div>
        {account && (
          <span className="legend">
            <i /> {ui.accountPage.valuationLegend}
          </span>
        )}
      </div>
      {q.isError ? (
        <LoadError error={q.error} />
      ) : (
        <LineChart points={points} labels={axisLabels(from, to)} axis={{ from, to }} height={170} color="#ffffff" areaColor="var(--lav)"
          marks={account ? (last ? [last] : []) : undefined} />
      )}
    </div>
  )
}

export function InvestmentsPage() {
  const accountsQ = useAccounts(true)
  const accounts = (accountsQ.data ?? []).filter((a) => a.kind === 'investment')
  const visible = accounts.filter((a) => !a.archived)
  const returnsQ = useInvestments()
  const data = returnsQ.data
  const [selected, setSelected] = useState<string>('')
  const current = selected || visible[0]?.id || ''
  const account = accounts.find((a) => a.id === current)
  const returns = data?.items ?? []
  // "Tutti i conti": the server's portfolio of every investment account,
  // with a return for each year (issue #120).
  const r = current === 'all' ? data?.all : returns.find((x) => x.account_id === current)
  const todayDate = data?.today ?? today()
  const year = Number(todayDate.slice(0, 4))
  const thisYear = r?.years.find((y) => y.year === year)
  const first = r?.years[0]
  const [valuing, setValuing] = useState(false)
  const openTx = useTransactionPanel()
  const cash = useAccounts().data?.find((a) => a.kind === 'cash')

  return (
    <Page
      title={ui.nav.investments}
      phone={{
        more: accounts.length > 0 ? [{ label: ui.investments.updateValue, onClick: () => setValuing(true) }] : [],
        primary: { label: ui.investments.newDeposit, onClick: () => openTx(null, { kind: 'transfer', account: cash?.id, to: current !== 'all' ? current : undefined }) },
      }}
      actions={
        <>
          <button type="button" className="btn" disabled={accounts.length === 0} onClick={() => setValuing(true)}>
            <Scale />
            {ui.investments.updateValue}
          </button>
          <button type="button" className="btn dark" onClick={() => openTx(null, { kind: 'transfer', account: cash?.id, to: current !== 'all' ? current : undefined })}>
            <ArrowLeftRight />
            {ui.investments.newDeposit}
          </button>
        </>
      }
    >
      {valuing && <ValuationDialog account={current !== 'all' ? account : undefined} onClose={() => setValuing(false)} />}
      {accountsQ.isError || returnsQ.isError ? (
        <LoadError error={accountsQ.error ?? returnsQ.error} className="card" />
      ) : accounts.length === 0 ? (
        <div className="card empty">{ui.investments.none}</div>
      ) : (
        <>
          <div className="tabs" role="tablist">
            <button type="button" role="tab" aria-selected={current === 'all'} onClick={() => setSelected('all')}>
              {ui.investments.allAccounts}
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
                  <div className="lbl">{ui.investments.currentValue}</div>
                  <div className="big num">{formatCents(r.total.value, { currency: true })}</div>
                  <div className="small muted">
                    {account?.last_valuation_date && current !== 'all' ? ui.investments.valuationOf(formatLong(account.last_valuation_date)) : current === 'all' ? '' : ui.investments.noValuation}
                  </div>
                </div>
                <div className="card">
                  <div className="lbl">{ui.investments.paidIn}</div>
                  <div className="big num">{formatCents(r.total.net_paid_in, { currency: true })}</div>
                  <div className="small muted">{first && ui.investments.paidInSince(shortMonth(first.from, true))}</div>
                  {r.total.cashback > 0 && <div className="small muted">{ui.investments.ofWhichCashback(formatCents(r.total.cashback))}</div>}
                </div>
                <div className="card">
                  <div className="lbl">{ui.investments.totalGain}</div>
                  <div className={`big num ${r.total.gain >= 0 ? 'up' : 'down'}`}>{formatCents(r.total.gain, { sign: true, currency: true })}</div>
                  <div className="small muted">
                    <span className={r.total.gain >= 0 ? 'up' : 'down'}>{formatBP(r.total.return_bp, { sign: true })}</span> {ui.investments.onPaidIn}
                  </div>
                </div>
                <div className="card fees">
                  <div className="lbl">{ui.investments.fees}</div>
                  <div className="big num">{formatCents(r.total.fees, { currency: true })}</div>
                  <div className="small">
                    {ui.investments.feesSince(Number(first?.from.slice(0, 4) ?? year))}
                    <br />
                    {ui.investments.feesNote}
                  </div>
                </div>
                <div className="card">
                  <div className="lbl">{ui.investments.thisYear}</div>
                  <div className={`big num ${(thisYear?.gain ?? 0) >= 0 ? 'up' : 'down'}`}>{formatCents(thisYear?.gain ?? 0, { sign: true, currency: true })}</div>
                  <div className="small muted">
                    <span className={(thisYear?.gain ?? 0) >= 0 ? 'up' : 'down'}>{formatBP(thisYear?.return_bp, { sign: true })}</span> {ui.investments.onAverage(year)}
                  </div>
                  <div className="small muted">
                    {ui.investments.fees}: <span className="num fees-ink">{formatCents(thisYear?.fees ?? 0, { currency: true })}</span>
                  </div>
                </div>
              </div>
              {first && <ValueOverTime account={current !== 'all' ? account : undefined} from={first.from} to={todayDate} />}
              <div className="inv-grid">
                <div className="card">
                  <div className="card-hd">
                    <h2>{ui.investments.byYear}</h2>
                    <span className="link">{ui.investments.euroGained}</span>
                  </div>
                  <BarChart
                    bars={r.years.map((y) => ({
                      label: String(y.year),
                      sub: y.year === year ? ui.investments.toDate : y.from.slice(5) !== '01-01' ? ui.investments.sinceMonth(monthName(Number(y.from.slice(5, 7)))) : undefined,
                      value: y.gain,
                      partial: y.year === year,
                    }))}
                  />
                </div>
                <div className="card">
                  <div className="card-hd">
                    <h2>{ui.investments.detail}</h2>
                    <span className="link">{ui.investments.formula}</span>
                  </div>
                  <table className="inv-table">
                    <thead>
                      <tr>
                        <th>{ui.investments.cols.year}</th>
                        <th>{ui.investments.cols.start}</th>
                        <th>{ui.investments.cols.paid}</th>
                        <th>{ui.investments.cols.end}</th>
                        <th>{ui.investments.cols.gain}</th>
                        <th>{ui.investments.cols.ret}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {[...r.years].reverse().map((y) => (
                        <tr key={y.year}>
                          <td>
                            {y.year}
                            {y.year === year && y.last_valuation && <small>{ui.investments.upTo(formatDayMonth(y.last_valuation))}</small>}
                            {y.year !== year && y.from.slice(5) !== '01-01' && <small>{ui.investments.since(formatDayMonth(y.from))}</small>}
                          </td>
                          {/* data-label: the column's name, shown above the value on a phone. */}
                          <td data-label={ui.investments.cols.start}><span className="num">{formatCents(y.start_value)}</span></td>
                          <td data-label={ui.investments.cols.paid}><span className="num">{formatCents(y.net_paid_in, { sign: true })}</span></td>
                          <td data-label={ui.investments.cols.end}><span className="num">{formatCents(y.end_value)}</span></td>
                          <td className={`num strong ${y.gain >= 0 ? 'up' : 'down'}`}>{formatCents(y.gain, { sign: true })}</td>
                          <td>
                            <span className={`ret ${y.gain < 0 ? 'neg' : ''}`}>{formatBP(y.return_bp, { sign: true })}</span>
                          </td>
                        </tr>
                      ))}
                      <tr className="total">
                        <td>{ui.investments.total}</td>
                        <td />
                        <td data-label={ui.investments.cols.paid}><span className="num">{formatCents(r.total.net_paid_in, { sign: true })}</span></td>
                        <td data-label={ui.investments.cols.end}><span className="num">{formatCents(r.total.value)}</span></td>
                        <td className={`num ${r.total.gain >= 0 ? 'up' : 'down'}`}>{formatCents(r.total.gain, { sign: true })}</td>
                        <td>
                          <span className="ret">{formatBP(r.total.return_bp, { sign: true })}</span>
                        </td>
                      </tr>
                    </tbody>
                  </table>
                  <p className="footnote">{ui.investments.footnote}</p>
                </div>
              </div>
            </>
          )}
        </>
      )}
    </Page>
  )
}
