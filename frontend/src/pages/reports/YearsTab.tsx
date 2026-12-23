import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { ChevronDown } from 'lucide-react'
import { Link } from 'react-router'
import { useAccounts, useCategories, useFirstOpening, useYearsReview } from '../../api/queries'
import type { Category, YearsReview } from '../../api/types'
import { categoryColor } from '../../components/CategoryPill'
import { LoadError } from '../../components/LoadError'
import { ui } from '../../i18n'
import { today } from '../../lib/dates'
import { formatBP, formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'
import { usePhone } from '../../lib/usePhone'
import { changeBP } from './year'
import { Change } from './YearTab'
import { compared, foldYears, hundred, rowHeat, worthParts, yearsChoices, yearsCSV, yearsWindow, type WorthKey, type YearsChoice } from './years'
import '../../styles/overview.css'
import '../../styles/year.css'
import '../../styles/years.css'

const eur = (v: number) => formatCents(v, { currency: true, cents: 'none' })
const signed = (v: number) => formatCents(v, { sign: true, currency: true, cents: 'none' })
const plain = (v: number) => formatCents(v, { cents: 'none' })

/** The choice on screen: the one asked for, or everything when the history
 * is not longer than it. */
const shownChoice = (choice: YearsChoice, choices: YearsChoice[]): YearsChoice => (choices.includes(choice) ? choice : 'all')

/** 3, 5, 10 years or everything; nothing when there is no choice to make. */
export function YearsPicker({ value, onChange, className = '' }: { value: YearsChoice; onChange: (v: YearsChoice) => void; className?: string }) {
  const choices = yearsChoices(useFirstOpening(), today())
  if (choices.length < 2) return null
  const on = shownChoice(value, choices)
  return (
    <div className={`seg ys-seg ${className}`} role="group" aria-label={ui.reports.years.choice}>
      {choices.map((c) => (
        <button type="button" key={c} aria-pressed={c === on} onClick={() => onChange(c)}>
          {c === 'all' ? ui.reports.years.all : ui.reports.years.n(Number(c))}
        </button>
      ))}
    </div>
  )
}

/** The height of a column as tall as the largest year, in px. */
const CHART_H = 230
/** Under LOW px the expenses are centred in their part of the column, under
 * LEAST they have no room (issue #274). */
const LOW = 34
const LEAST = 14

function Hero({ y, hidden, onYear }: { y: YearsReview; hidden: boolean; onYear: (year: number) => void }) {
  const t = ui.reports.years
  const s = y.summary
  const first = y.years[0]!
  const last = y.years[y.years.length - 1]!
  const n = y.years.length
  const top = Math.max(1, ...y.years.map((c) => Math.max(c.summary.income, c.summary.expenses)))
  const px = (v: number) => Math.round((v / top) * CHART_H)
  const best = y.years.reduce((m, c) => (c.summary.put_aside > m.summary.put_aside ? c : m), first)
  const change = (of: 'income' | 'expenses', goodWhenUp: boolean) => {
    const c = compared(y, (x) => x.summary[of])
    return c && (
      <div className="c">
        <Change bp={changeBP(c.to, c.from)} goodWhenUp={goodWhenUp} /> {t.change(String(y.compare!.from), String(y.compare!.to))}
      </div>
    )
  }
  const masked = (v: string) => (hidden ? '•••' : v)
  const gained = y.net_worth.end - y.net_worth.start
  return (
    <section className="hero yr-hero ys-hero">
      <div>
        <div className="yr-k">{t.title(n, String(first.year), String(last.year))}</div>
        <div className={`yr-big num ${s.put_aside < 0 ? 'neg' : ''}`}>{eur(Math.abs(s.put_aside))}</div>
        <p className="yr-lead">
          {s.put_aside >= 0 ? ui.reports.year.putAsideLead(formatBP(s.put_aside_bp, { whole: true })) : ui.reports.year.overspentLead}
          {n > 1 && first.summary.put_aside_bp !== null && last.summary.put_aside_bp !== null && (
            <>
              <br />
              {(last.partial ? t.sharesNow : t.shares)(String(first.year), formatBP(first.summary.put_aside_bp, { whole: true }), formatBP(last.summary.put_aside_bp, { whole: true }), String(last.year))}
            </>
          )}
        </p>
        <div className="yr-stats">
          <div className="yr-stat">
            <div className="lbl">{ui.reports.year.income}</div>
            <div className="v num">{eur(s.income)}</div>
            {change('income', true)}
          </div>
          <div className="yr-stat">
            <div className="lbl">{ui.reports.year.expenses}</div>
            <div className="v num">{eur(s.expenses)}</div>
            {change('expenses', false)}
          </div>
          <div className="yr-stat">
            <div className="lbl">{ui.reports.year.netWorth}</div>
            <div className="v num">{eur(y.net_worth.end)}</div>
            <div className="c">
              {ui.reports.year.nwFrom(masked(eur(y.net_worth.start)))} · <span className={`num ${gained >= 0 ? 'up' : 'down'}`}>{formatCents(gained, { sign: true, cents: 'none' })}</span>
            </div>
          </div>
          <div className="yr-stat">
            <div className="lbl">{t.best}</div>
            <div className="v">{best.year}</div>
            <div className="c">{best.summary.put_aside >= 0 ? t.bestSub(masked(eur(best.summary.put_aside))) : t.over(masked(eur(-best.summary.put_aside)))}</div>
          </div>
        </div>
      </div>
      <div>
        <div className="ys-legend">
          <span><i className="put" />{t.legendPut}</span>
          <span><i className="exp" />{ui.reports.year.expenses}</span>
          {y.years.some((c) => c.summary.put_aside < 0) && <span><i className="over" />{t.legendOver}</span>}
          <span className="note">{t.legendIncome}</span>
        </div>
        <div className={`ys-cols ${n > 7 ? 'many' : ''} ${n > 10 ? 'dense' : ''}`} style={{ '--n': n } as CSSProperties}>
          {y.years.map((c) => {
            const { expenses, put_aside, put_aside_bp } = c.summary
            const spent = px(put_aside < 0 ? c.summary.income : expenses)
            const share = put_aside_bp === null ? '—' : formatBP(n > 7 ? Math.round(put_aside_bp / 100) * 100 : put_aside_bp, { whole: true })
            return (
              <button type="button" key={c.year} className="ys-col" title={t.openYear(String(c.year))} aria-label={`${t.openYear(String(c.year))}: ${t.legendPut} ${share}`} onClick={() => onYear(c.year)}>
                <b className={put_aside < 0 ? 'neg' : ''}>{share}</b>
                {put_aside !== 0 && <i className={put_aside > 0 ? 'put' : 'over'} style={{ height: Math.max(2, px(Math.abs(put_aside))) }} />}
                <i className={`exp ${spent < LOW ? 'low' : ''}`} style={{ height: spent }}>{n <= 7 && spent >= LEAST && <span className="num">{plain(expenses)}</span>}</i>
                <span className="y">
                  {n > 10 ? `’${String(c.year).slice(2)}` : c.year}
                  <small className="num">{formatCents(put_aside, { sign: true, cents: 'none' })}</small>
                </span>
              </button>
            )
          })}
        </div>
      </div>
    </section>
  )
}

interface CatRow {
  key: string
  name: string
  color: string
  spent: number[]
  total: number
  /** The category in the address of Movimenti; none for the folded ones. */
  query?: string
}

function WhereItWent({ y, categories, onYear }: { y: YearsReview; categories: Category[]; onYear: (year: number) => void }) {
  const t = ui.reports.years
  const phone = usePhone()
  const [open, setOpen] = useState<string | null>(null)
  // Many years scroll sideways: the table starts from the latest ones.
  const scroll = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (scroll.current) scroll.current.scrollLeft = scroll.current.scrollWidth
  }, [y, phone])
  const { shown, others } = foldYears(y.categories, 6)
  const rows: CatRow[] = shown.map((c) => {
    const cat = categories.find((x) => x.id === c.category_id)
    return { key: c.category_id ?? 'none', name: cat?.name ?? ui.tx.uncategorised, color: cat ? categoryColor(cat, categories) : '#9e9e9e', spent: c.spent, total: c.total, query: c.category_id ?? 'none' }
  })
  if (others) rows.push({ key: 'others', name: ui.reports.year.others(others.count), color: '#a5a4ad', spent: others.spent, total: others.total })
  const change = (values: number[]) => {
    const c = compared(y, (_, i) => values[i]!)
    return c && <Change bp={changeBP(c.to, c.from)} goodWhenUp={false} />
  }
  const amount = (r: CatRow, i: number) => {
    const c = y.years[i]!
    if (r.spent[i] === 0) return '—'
    return r.query ? <Link className="num" to={`/movimenti?category=${r.query}&from=${c.from}&to=${c.to}`}>{plain(r.spent[i]!)}</Link> : <span className="num">{plain(r.spent[i]!)}</span>
  }
  const heat = (k: number) => ({ '--k': k.toFixed(2) }) as CSSProperties
  const span = y.compare ? `${y.compare.from} → ${y.compare.to}` : ''
  return (
    <section className="card yr-card">
      <div className="card-hd">
        <h2>{t.whereTitle}</h2>
        <span className="muted small">{y.years.length > 1 ? t.whereSub : t.whereSubOne}</span>
      </div>
      {rows.length === 0 ? (
        <div className="empty">{t.empty}</div>
      ) : phone ? (
        <div className="ys-rows">
          {span && <div className="ys-rows-hd muted">{span}</div>}
          {rows.map((r) => (
            <div key={r.key}>
              <button type="button" className="ys-row" aria-expanded={open === r.key} onClick={() => setOpen(open === r.key ? null : r.key)}>
                <b className="name">{r.name}</b>
                <span className="cells">{rowHeat(r.spent).map((k, i) => <i key={i} style={heat(k)} />)}</span>
                <span className="r num">{plain(r.total)}</span>
                {y.compare ? <span className="chg">{change(r.spent)}</span> : <ChevronDown />}
              </button>
              {open === r.key && (
                <div className="ys-amounts">
                  {y.years.map((c, i) => (
                    <div key={c.year}><span className="muted">{c.year}</span><b>{amount(r, i)}</b></div>
                  ))}
                </div>
              )}
            </div>
          ))}
        </div>
      ) : (
        <div className="rep-scroll" ref={scroll}>
          <table className="ys-table">
            <thead>
              <tr>
                <th>{ui.reports.category}</th>
                {y.years.map((c) => (
                  <th key={c.year}><button type="button" title={t.openYear(String(c.year))} onClick={() => onYear(c.year)}>{c.year}</button></th>
                ))}
                {y.years.length > 1 && <th>{ui.reports.total}</th>}
                {span && <th className="chg">{span}</th>}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => {
                const k = rowHeat(r.spent)
                return (
                  <tr key={r.key}>
                    <th scope="row"><span className="cat-cell"><i className="cat-dot" style={{ '--c': r.color } as CSSProperties} />{r.name}</span></th>
                    {y.years.map((c, i) => <td key={c.year} className="cell" style={heat(k[i]!)}>{amount(r, i)}</td>)}
                    {y.years.length > 1 && <td className="num">{plain(r.total)}</td>}
                    {span && <td className="chg">{change(r.spent)}</td>}
                  </tr>
                )
              })}
            </tbody>
            <tfoot>
              <tr>
                <th scope="row">{ui.reports.year.expenses}</th>
                {y.years.map((c) => <td key={c.year} className="num">{plain(c.summary.expenses)}</td>)}
                {y.years.length > 1 && <td className="num">{plain(y.summary.expenses)}</td>}
                {span && <td className="chg">{change(y.years.map((c) => c.summary.expenses))}</td>}
              </tr>
            </tfoot>
          </table>
        </div>
      )}
      {rows.length > 0 && <p className="muted small yr-note">{phone ? t.wherePhone : t.whereNote}</p>}
    </section>
  )
}

const WORTH_COLOR: Record<WorthKey, string> = {
  start: 'var(--ys-start)', opening: 'var(--lav)', putAside: 'var(--violet)', gain: 'var(--green)', fees: 'var(--red)',
}

function WhereItComesFrom({ y }: { y: YearsReview }) {
  const t = ui.reports.years
  const { up, down } = worthParts(y)
  const total = up.reduce((s, p) => s + p.value, 0)
  const before = String(y.years[0]!.year - 1)
  const label = (key: WorthKey, value: number) =>
    ({
      start: value > 0 ? t.nwStart(before) : t.nwStartNegative(before),
      opening: value > 0 ? t.nwOpening : t.nwOpeningNegative,
      putAside: value > 0 ? t.nwPutAside(y.years.length) : t.nwOverspent,
      gain: value > 0 ? t.nwGain : t.nwLoss,
      fees: t.nwFees,
    })[key]
  if (up.length === 0) return null
  const amount = (p: { key: WorthKey; value: number }) => (p.key === 'start' ? eur(p.value) : signed(p.value))
  // The amounts are in the bar when each part has the room for its own (and
  // the card is wide: years.css); otherwise, and for what lowers the net
  // worth, in the list below.
  const inside = up.every((p) => p.value / total >= 0.12)
  return (
    <section className="card yr-card">
      <div className="card-hd">
        <h2>{t.nwTitle}</h2>
        <b className="num">{eur(y.net_worth.end)}</b>
      </div>
      <div className={`ys-worth ${inside ? 'inside' : ''}`}>
        <div className="bar">
          {up.map((p) => (
            <div key={p.key} style={{ flexGrow: p.value / total }}>
              <i className={p.key} style={{ background: WORTH_COLOR[p.key] }}><b className="num">{amount(p)}</b></i>
              <small>{label(p.key, p.value)}</small>
            </div>
          ))}
        </div>
        <div className="parts">
          {[...up, ...down].map((p) => (
            <div key={p.key} className={p.value > 0 ? 'up-part' : ''}>
              <i style={{ background: p.value > 0 ? WORTH_COLOR[p.key] : 'transparent' }} className={p.value > 0 ? '' : 'minus'} />
              <span>
                <b className={`num ${p.value < 0 ? 'down' : ''}`}>{amount(p)}</b>
                <small>{label(p.key, p.value)}</small>
              </span>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}

/** The height the columns of the investments share above and below zero. */
const INV_H = 190

function Investments({ y }: { y: YearsReview }) {
  const t = ui.reports.years
  const phone = usePhone()
  const top = Math.max(0, ...y.years.map((c) => c.investments?.gain ?? 0))
  const low = Math.max(0, ...y.years.map((c) => -(c.investments?.gain ?? 0)))
  const scale = Math.max(1, top + low)
  return (
    <section className="card yr-card">
      <div className="card-hd">
        <h2>{ui.reports.year.investTitle}</h2>
        <span className="muted small">{t.investSub}</span>
      </div>
      {!phone && y.years.length <= 7 ? (
        <div className="ys-inv-cols" style={{ '--n': y.years.length } as CSSProperties}>
          {y.years.map((c) => {
            const g = c.investments?.gain ?? 0
            const value = <span className={`num ${g > 0 ? 'up' : g < 0 ? 'down' : ''}`}>{c.investments ? formatCents(g, { sign: true, cents: 'none' }) : '—'}</span>
            const bar = <i className={g > 0 ? 'gain' : 'loss'} style={{ height: Math.max(2, Math.round((Math.abs(g) / scale) * INV_H)) }} />
            return (
              <div key={c.year}>
                <div className="above" style={{ height: Math.round((top / scale) * INV_H) + 22 }}>{g >= 0 && value}{g > 0 && bar}</div>
                <div className="below" style={{ height: low > 0 ? Math.round((low / scale) * INV_H) + 24 : 6 }}>{g < 0 && bar}{g < 0 && value}</div>
                <b>{c.year}</b>
                <small className="muted">{c.investments ? formatBP(c.investments.return_bp, { sign: true }) : ''}</small>
              </div>
            )
          })}
        </div>
      ) : (
        /* Bars from one line, a loss to its left and a gain to its right. */
        <div className="ys-inv">
          {y.years.map((c) => {
            const g = c.investments?.gain ?? 0
            return (
              <div key={c.year}>
                <b>{c.year}</b>
                <span className="bar">
                  {g !== 0 && <i className={g > 0 ? 'gain' : 'loss'} style={{ left: `${((g > 0 ? low : low + g) / scale) * 100}%`, width: `${(Math.abs(g) / scale) * 100}%` }} />}
                  {low > 0 && <u style={{ left: `${(low / scale) * 100}%` }} />}
                </span>
                <span className={`r num ${g > 0 ? 'up' : g < 0 ? 'down' : ''}`}>{c.investments ? formatCents(g, { sign: true, cents: 'none' }) : '—'}</span>
                <span className="chg muted">{c.investments ? formatBP(c.investments.return_bp, { sign: true }) : ''}</span>
              </div>
            )
          })}
        </div>
      )}
    </section>
  )
}

function OutOfAHundred({ y, categories }: { y: YearsReview; categories: Category[] }) {
  const t = ui.reports.years
  const phone = usePhone()
  const { shown, others } = foldYears(y.categories, 5)
  const parts = shown.map((c) => {
    const cat = categories.find((x) => x.id === c.category_id)
    return { key: c.category_id ?? 'none', name: cat?.name ?? ui.tx.uncategorised, tint: `color-mix(in srgb, ${cat ? categoryColor(cat, categories) : '#9e9e9e'} 30%, var(--container))` }
  })
  // A number needs its room: below it only the colour is left.
  const least = phone ? 5 : 3
  const piece = (key: string, name: string, v: number, style: CSSProperties) =>
    v > 0 && <i key={key} title={`${name}: ${v}`} style={{ flexGrow: v, ...style }}>{v >= least ? v : ''}</i>
  return (
    <section className="card yr-card">
      <div className="card-hd">
        <h2>{t.hundredTitle}</h2>
        <span className="muted small">{t.hundredSub}</span>
      </div>
      <div className="ys-hundred">
        {y.years.map((c, i) => {
          const h = hundred(c, shown.map((s) => s.spent[i]!))
          return (
            <div key={c.year}>
              <b>{c.year}</b>
              {h ? (
                <span>
                  <span className="bar">
                    {parts.map((p, j) => piece(p.key, p.name, h.parts[j]!, { background: p.tint }))}
                    {piece('others', t.others, h.others, { background: 'var(--inset)' })}
                    {piece('put', t.putAside, h.putAside, { background: 'var(--violet)', color: 'var(--on-violet)' })}
                  </span>
                  {h.over > 0 && <small className="down">{t.over(`${h.over} €`)}</small>}
                </span>
              ) : (
                <span className="muted small">{t.noIncome}</span>
              )}
            </div>
          )
        })}
      </div>
      <div className="ys-hundred-legend">
        {parts.map((p) => <span key={p.key}><i style={{ background: p.tint }} />{p.name}</span>)}
        {others && <span><i style={{ background: 'var(--inset)' }} />{t.others}</span>}
        <span><i style={{ background: 'var(--violet)' }} /><b>{t.putAside}</b></span>
      </div>
    </section>
  )
}

/** Resoconti › Anni: the last years side by side (issue #272). */
export function YearsTab({ choice, onYear, onCSV }: {
  choice: YearsChoice
  /** Opens the Anno tab on a year. */
  onYear: (year: number) => void
  onCSV: (csv: (() => string) | null, window?: { from: string; to: string }) => void
}) {
  const accounts = useAccounts(true)
  const first = useFirstOpening()
  const now = today()
  const win = yearsWindow(shownChoice(choice, yearsChoices(first, now)), first, now)
  const q = useYearsReview(win, !!accounts.data)
  const y = q.data
  const hidden = usePrivate()
  const categories = useCategories().data ?? []
  useEffect(() => {
    if (!y) return
    onCSV(() => yearsCSV(y), { from: y.from, to: y.to })
    return () => onCSV(null)
  }, [y, onCSV])
  const error = accounts.isError ? accounts.error : q.error
  if (error) return <LoadError error={error} className="card" />
  if (!y) return null
  const invested = y.years.some((c) => c.investments)
  const last = y.years[y.years.length - 1]!
  return (
    <>
      <Hero y={y} hidden={hidden} onYear={onYear} />
      <div className="yr-grid ys-grid">
        <WhereItWent y={y} categories={categories} onYear={onYear} />
        <WhereItComesFrom y={y} />
        <div className={`ys-last ${invested ? 'pair' : ''}`}>
          {invested && <Investments y={y} />}
          <OutOfAHundred y={y} categories={categories} />
        </div>
      </div>
      {y.partial && (
        <p className="muted small yr-foot">
          {ui.reports.years.partial(String(last.year))} {y.compare && ui.reports.years.partialCompare(String(y.compare.from), String(y.compare.to))}
        </p>
      )}
    </>
  )
}
