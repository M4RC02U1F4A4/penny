import { useEffect, useState, type CSSProperties, type ReactNode } from 'react'
import { Sparkles } from 'lucide-react'
import { Link } from 'react-router'
import { useYearReview } from '../../api/queries'
import type { Category, YearReview } from '../../api/types'
import { categoryColor } from '../../components/CategoryPill'
import { LoadError } from '../../components/LoadError'
import { ui } from '../../i18n'
import { formatDayMonthLong, monthName, today } from '../../lib/dates'
import { formatBP, formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'
import { changeBP, monthBars, topCategories, yearCSV } from './year'
import { storyYear } from './story'
import { YearStory } from './YearStory'
import { useYearNames } from './yearNames'
import '../../styles/overview.css'
import '../../styles/year.css'

const eur = (v: number) => formatCents(v, { currency: true, cents: 'none' })

/** A list in the interface's language: «agosto e dicembre». */
const list = (items: string[]) => new Intl.ListFormat(ui.format.locale, { type: 'conjunction' }).format(items)

/** A change on the year before, coloured by whether it is good news. */
export function Change({ bp, goodWhenUp }: { bp: number | null; goodWhenUp: boolean }) {
  if (bp === null) return <span className="muted">—</span>
  // Under 0,05% the rounded text would read «−0%»: the same, then.
  if (Math.abs(bp) < 5) return <span className="muted">=</span>
  const good = bp > 0 === goodWhenUp
  return <span className={good ? 'up' : 'down'}>{formatBP(bp, { sign: true, whole: true })}</span>
}

/** The height of the months' chart, in px. */
const CHART_H = 180

function Hero({ y, hidden, onStory }: { y: YearReview; hidden: boolean; onStory?: () => void }) {
  const s = y.summary
  const p = y.previous_summary
  const prevYear = String(y.year - 1)
  const masked = (v: string) => (hidden ? '•••' : v)
  const diff = s.put_aside - p.put_aside
  const bars = monthBars(y.months, y.year)
  const reached = bars.filter((b) => b.put_aside !== null)
  // One scale above and below the line, which sits where the largest month
  // of each side leaves it (issue #269).
  const top = Math.max(0, ...reached.map((b) => b.put_aside!))
  const low = Math.max(0, ...reached.map((b) => -b.put_aside!))
  const up = low === 0 ? CHART_H : Math.round((top / (top + low)) * CHART_H)
  const best = reached.reduce<(typeof reached)[number] | null>((m, b) => (b.put_aside! > 0 && (!m || b.put_aside! > m.put_aside!) ? b : m), null)
  const negative = reached.filter((b) => b.put_aside! < 0)
  const average = reached.length > 0 ? Math.round(s.put_aside / reached.length) : 0
  const month = (start: string) => monthName(Number(start.slice(5, 7)))
  return (
    <section className="hero yr-hero">
      <div className="yr-hero-main">
        <div className="yr-k-row">
          <div className="yr-k">
            {ui.reports.year.title(String(y.year))} · {formatDayMonthLong(y.from)} – {formatDayMonthLong(y.to)}
          </div>
          {onStory && (
            <button type="button" className="yr-story-btn" onClick={onStory}>
              <Sparkles />
              {ui.reports.story.open}
            </button>
          )}
        </div>
        {/* A year that spent more than came in: the amount over, and a lead saying so. */}
        <div className={`yr-big num ${s.put_aside < 0 ? 'neg' : ''}`}>{eur(Math.abs(s.put_aside))}</div>
        <p className="yr-lead">
          {s.put_aside >= 0 ? ui.reports.year.putAsideLead(formatBP(s.put_aside_bp)) : ui.reports.year.overspentLead}
          {p.put_aside_bp !== null && (
            <>
              <br />
              {(diff >= 0 ? ui.reports.year.prevMore : ui.reports.year.prevLess)(prevYear, formatBP(p.put_aside_bp), masked(eur(Math.abs(diff))))}
            </>
          )}
        </p>
        <div className="yr-stats">
          <div className="yr-stat">
            <div className="lbl">{ui.reports.year.income}</div>
            <div className="v num">{eur(s.income)}</div>
            <div className="c">
              <Change bp={changeBP(s.income, p.income)} goodWhenUp /> {ui.reports.year.vsPrev(prevYear)}
            </div>
          </div>
          <div className="yr-stat">
            <div className="lbl">{ui.reports.year.expenses}</div>
            <div className="v num">{eur(s.expenses)}</div>
            <div className="c">
              <Change bp={changeBP(s.expenses, p.expenses)} goodWhenUp={false} /> {ui.reports.year.vsPrev(prevYear)}
            </div>
          </div>
          <div className="yr-stat">
            <div className="lbl">{ui.reports.year.netWorth}</div>
            <div className="v num">{eur(y.net_worth.end)}</div>
            <div className="c">
              {ui.reports.year.nwFrom(masked(eur(y.net_worth.start)))} ·{' '}
              <span className={`num ${y.net_worth.end >= y.net_worth.start ? 'up' : 'down'}`}>{formatCents(y.net_worth.end - y.net_worth.start, { sign: true, cents: 'none' })}</span>
            </div>
          </div>
        </div>
      </div>
      <div className="yr-hero-chart">
        <div className="yr-cap">
          <span>{ui.reports.year.chartTitle}</span>
          <span>{ui.reports.year.average(masked(eur(average)))}</span>
        </div>
        <div className="yr-cols" role="img" aria-label={ui.reports.year.chartTitle} style={{ '--up': `${up}px`, '--down': `${CHART_H - up}px` } as CSSProperties}>
          {bars.map((b) => (
            <div key={b.start} className="yr-col">
              <div className="pos">{b.put_aside !== null && b.put_aside > 0 && <i style={{ height: `${(b.put_aside / top) * 100}%` }} />}</div>
              <div className="neg">{b.put_aside !== null && b.put_aside < 0 && <i style={{ height: `${(-b.put_aside / low) * 100}%` }} />}</div>
              <span className="m">{monthName(Number(b.start.slice(5, 7))).charAt(0).toUpperCase()}</span>
            </div>
          ))}
        </div>
        {(best || negative.length > 0) && (
          <p className="yr-lead small">
            {best && ui.reports.year.best(month(best.start), masked(formatCents(best.put_aside!, { sign: true, currency: true, cents: 'none' })))}{' '}
            {negative.length > 0 && ui.reports.year.negative(list(negative.map((b) => month(b.start))))}
          </p>
        )}
      </div>
    </section>
  )
}

function WhereItWent({ y, categories }: { y: YearReview; categories: Category[] }) {
  const { shown, others } = topCategories(y.categories)
  const top = Math.max(1, ...shown.map((c) => c.spent), others?.spent ?? 0)
  const row = (key: string, label: ReactNode, color: string, spent: number, previous: number) => (
    <div className="yr-cat" key={key}>
      <span className="cat-dot" style={{ ['--c' as string]: color }} />
      <b className="name">{label}</b>
      <span className="track">
        <i style={{ width: `${(spent / top) * 100}%`, background: color }} />
      </span>
      <span className="r num">{eur(spent)}</span>
      <span className="chg">
        <Change bp={changeBP(spent, previous)} goodWhenUp={false} />
      </span>
    </div>
  )
  return (
    <section className="card yr-card">
      <div className="card-hd">
        <h2>{ui.reports.year.whereTitle}</h2>
        <span className="muted small">{ui.reports.year.whereSub(String(y.year - 1))}</span>
      </div>
      {shown.length === 0 && <div className="empty">{ui.reports.year.empty}</div>}
      {shown.map((c) => {
        const cat = categories.find((x) => x.id === c.category_id)
        const name = cat?.name ?? ui.tx.uncategorised
        const link = <Link to={`/movimenti?category=${c.category_id ?? 'none'}&from=${y.from}&to=${y.to}`}>{name}</Link>
        return row(c.category_id ?? 'none', link, cat ? categoryColor(cat, categories) : '#9e9e9e', c.spent, c.previous)
      })}
      {others && row('others', ui.reports.year.others(others.count), '#a5a4ad', others.spent, others.previous)}
      {shown.length > 0 && <p className="muted small yr-note">{ui.reports.year.whereNote}</p>}
    </section>
  )
}

function Investments({ inv, accountName }: { inv: NonNullable<YearReview['investments']>; accountName: (id: string) => string }) {
  return (
    <section className="card yr-card">
      <div className="card-hd">
        <h2>{ui.reports.year.investTitle}</h2>
        <span className="muted small">{ui.reports.year.investSub}</span>
      </div>
      <div className="yr-minis">
        <div className="yr-mini">
          <div className="lbl">{ui.reports.year.paidIn}</div>
          <div className="v num">{eur(inv.paid_in)}</div>
        </div>
        <div className="yr-mini">
          <div className="lbl">{ui.reports.year.gain}</div>
          <div className={`v num ${inv.gain >= 0 ? 'up' : 'down'}`}>{formatCents(inv.gain, { sign: true, currency: true, cents: 'none' })}</div>
          <div className="lbl">{ui.reports.year.onCapital(formatBP(inv.return_bp, { sign: true }))}</div>
        </div>
      </div>
      {inv.accounts.map((a) => (
        <div className="yr-acc" key={a.account_id}>
          <b>{accountName(a.account_id)}</b>
          <span className={`r num ${a.gain >= 0 ? 'up' : 'down'}`}>{formatCents(a.gain, { sign: true, currency: true, cents: 'none' })}</span>
          <span className={`chg ${(a.return_bp ?? 0) >= 0 ? 'up' : 'down'}`}>{formatBP(a.return_bp, { sign: true })}</span>
        </div>
      ))}
      <p className="muted small yr-note">{ui.reports.year.investNote}</p>
    </section>
  )
}

export function YearTab({ year, onCSV }: { year: string; onCSV: (csv: (() => string) | null, window?: { from: string; to: string }) => void }) {
  const q = useYearReview(year)
  const y = q.data
  const hidden = usePrivate()
  const names = useYearNames()
  const [story, setStory] = useState(false)
  const { categories, merchants } = names
  useEffect(() => {
    if (!y) return
    onCSV(() => yearCSV(y), { from: y.from, to: y.to })
    return () => onCSV(null)
  }, [y, onCSV])
  if (q.isError) return <LoadError error={q.error} className="card" />
  if (!y) return null

  const prevYear = String(y.year - 1)
  const { seriesName, budgetName, budgetPeriod } = names
  const kept = y.budgets.items.filter((b) => b.over === 0).length
  const overs = y.budgets.items.filter((b) => b.over > 0)
  const share = formatBP(y.summary.expenses > 0 ? Math.round((y.recurring.total / y.summary.expenses) * 10000) : null, { whole: true })

  return (
    <>
      {/* The story of the year opens again here while Panoramica offers it
          (issue #236); never with the amounts hidden. */}
      <Hero y={y} hidden={hidden} onStory={!hidden && storyYear(today()) === y.year ? () => setStory(true) : undefined} />
      {story && <YearStory year={y.year} onClose={() => setStory(false)} />}
      <div className={`yr-grid ${y.investments ? 'two' : ''}`}>
        <WhereItWent y={y} categories={categories} />
        {y.investments && <Investments inv={y.investments} accountName={names.accountName} />}
      </div>
      <div className="yr-grid three">
        <section className="card yr-card yr-facts">
          <h2>{ui.reports.year.recurringTitle}</h2>
          {y.recurring.series.length === 0 ? (
            <p className="muted small">{ui.reports.year.noRecurring}</p>
          ) : (
            <>
              <div className="yr-big2 num">{eur(y.recurring.total)}</div>
              <div className="muted small">{ui.reports.year.recurringSub(y.recurring.series.length, share)}</div>
              <div className="yr-rows">
                {y.recurring.series.slice(0, 2).map((s) => (
                  <div className="yr-row" key={s.series_id}>
                    <span>{seriesName(s.series_id)}</span>
                    <b className="num">{eur(s.total)}</b>
                  </div>
                ))}
                {y.recurring.new.length > 0 && (
                  <div className="yr-row">
                    <span>{ui.reports.year.newIn(String(y.year))}</span>
                    <span className="yr-pills">
                      {y.recurring.new.map((id) => (
                        <span className="tag review" key={id}>
                          {seriesName(id)}
                        </span>
                      ))}
                    </span>
                  </div>
                )}
              </div>
            </>
          )}
        </section>
        <section className="card yr-card yr-facts">
          <h2>{ui.reports.year.movementsTitle}</h2>
          <div className="yr-big2">{y.movements.count.toLocaleString(ui.format.locale)}</div>
          <div className="muted small">{ui.reports.year.movementsSub(y.movements.merchants)}</div>
          <div className="yr-rows">
            {y.movements.top_merchants.map((m) => (
              <div className="yr-row" key={m.merchant_id}>
                <span>{merchants.find((x) => x.id === m.merchant_id)?.name ?? ''}</span>
                <span className="muted">
                  <b className="ink">{ui.reports.year.times(m.count)}</b> · <span className="num">{eur(m.total)}</span>
                </span>
              </div>
            ))}
          </div>
        </section>
        <section className="card yr-card yr-facts">
          <h2>{ui.reports.year.budgetsTitle}</h2>
          {y.budgets.items.length === 0 ? (
            <p className="muted small">{ui.reports.year.noBudgets}</p>
          ) : (
            <>
              <div className="yr-big2">{ui.reports.year.kept(kept, y.budgets.items.length)}</div>
              <div className="muted small">{ui.reports.year.keptSub}</div>
            </>
          )}
          <div className="yr-rows">
            {overs.map((b) => (
              <div className="yr-row" key={b.budget_id}>
                <span>{budgetName(b.budget_id)}</span>
                <span className="down">
                  {b.periods === 1 ? ui.reports.year.over : ui.reports.year.overIn(b.over, b.periods, budgetPeriod(b.budget_id))}
                </span>
              </div>
            ))}
            {y.cashback !== 0 && (
              <div className="yr-row">
                <span>{ui.reports.year.cashback}</span>
                <b className="num up">{formatCents(y.cashback, { sign: true, currency: true, cents: 'none' })}</b>
              </div>
            )}
          </div>
        </section>
      </div>
      {y.partial && <p className="muted small yr-foot">{ui.reports.year.partial(prevYear)}</p>}
    </>
  )
}
