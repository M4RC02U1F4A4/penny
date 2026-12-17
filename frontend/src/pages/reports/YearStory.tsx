import { useEffect, useState, type ReactNode } from 'react'
import { useNavigate } from 'react-router'
import { ArrowRight, Sparkles, X } from 'lucide-react'
import { useYearReview } from '../../api/queries'
import type { YearReview } from '../../api/types'
import { ui } from '../../i18n'
import { monthName, today } from '../../lib/dates'
import { formatBP, formatCents } from '../../lib/money'
import { usePrivate } from '../../lib/privacy'
import { usePhone } from '../../lib/usePhone'
import { changeBP, monthBars } from './year'
import { hideNotice, noticeHidden, storyCards, storyYear, type StoryCard } from './story'
import { useYearNames } from './yearNames'
import '../../styles/story.css'

const eur = (v: number) => formatCents(v, { currency: true, cents: 'none' })
const month = (start: string) => monthName(Number(start.slice(5, 7)))

/** One card of the story: its label on top, then what it tells. */
function Card({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <div className="st-k">{label}</div>
      {children}
    </>
  )
}

function Cards({ card, y, onReports }: { card: StoryCard; y: YearReview; onReports: () => void }) {
  const n = useYearNames()
  const s = y.summary
  const p = y.previous_summary
  const year = String(y.year)
  const prevYear = String(y.year - 1)
  switch (card) {
    case 'putAside': {
      const bars = monthBars(y.months, y.year)
      const reached = bars.filter((b) => b.put_aside !== null)
      const scale = Math.max(1, ...reached.map((b) => Math.abs(b.put_aside!)))
      const best = reached.reduce<(typeof reached)[number] | null>((m, b) => (b.put_aside! > 0 && (!m || b.put_aside! > m.put_aside!) ? b : m), null)
      const diff = s.put_aside - p.put_aside
      return (
        <Card label={ui.reports.year.title(year)}>
          <div className={`st-huge ${s.put_aside < 0 ? 'neg' : ''}`}>{eur(Math.abs(s.put_aside))}</div>
          <p className="st-txt">{s.put_aside >= 0 ? ui.reports.year.putAsideLead(formatBP(s.put_aside_bp)) : ui.reports.year.overspentLead}</p>
          {p.put_aside_bp !== null && (
            <p className="st-txt">
              {ui.reports.story.prevShare(prevYear, formatBP(p.put_aside_bp))} <b>{(diff >= 0 ? ui.reports.story.more : ui.reports.story.less)(eur(Math.abs(diff)))}</b>
            </p>
          )}
          <div className="st-bars">
            {bars.map((b) => (
              <i
                key={b.start}
                className={b.put_aside === null ? 'none' : b.put_aside < 0 ? 'neg' : b === best ? 'best' : ''}
                style={{ height: b.put_aside === null ? 4 : `${Math.max(4, (Math.abs(b.put_aside) / scale) * 100)}%` }}
              />
            ))}
          </div>
          {best && <p className="st-txt small">{ui.reports.story.best(month(best.start), formatCents(best.put_aside!, { sign: true, currency: true, cents: 'none' }))}</p>}
        </Card>
      )
    }
    case 'where': {
      const top = y.categories.filter((c) => c.spent > 0).slice(0, 4)
      const max = Math.max(1, ...top.map((c) => c.spent))
      const change = changeBP(s.expenses, p.expenses)
      const moves = top.filter((c) => c.previous > 0).map((c) => ({ c, bp: changeBP(c.spent, c.previous)! }))
      const rise = moves.reduce<(typeof moves)[number] | null>((m, x) => (x.bp > 0 && (!m || x.bp > m.bp) ? x : m), null)
      const fall = moves.reduce<(typeof moves)[number] | null>((m, x) => (x.bp < 0 && (!m || x.bp < m.bp) ? x : m), null)
      return (
        <Card label={ui.reports.year.whereTitle}>
          <div className="st-huge mid">{eur(s.expenses)}</div>
          <p className="st-txt">
            {change === null ? ui.reports.story.whereLeadPlain : ui.reports.story.whereLead(formatBP(Math.abs(change), { whole: true }), prevYear, change > 0)}
          </p>
          <div className="st-list">
            {top.map((c, i) => (
              <div key={c.category_id ?? 'none'}>
                <div className="st-li">
                  <span className="st-n">{i + 1}</span>
                  <span className="st-name">{n.categoryName(c.category_id)}</span>
                  <b>{eur(c.spent)}</b>
                </div>
                <div className="st-bar">
                  <i style={{ width: `${(c.spent / max) * 100}%` }} />
                </div>
              </div>
            ))}
          </div>
          {(rise || fall) && (
            <span className="st-tag">
              {rise && (
                <>
                  {n.categoryName(rise.c.category_id)} <b className="r">{formatBP(rise.bp, { sign: true, whole: true })}</b>
                </>
              )}
              {rise && fall && ' · '}
              {fall && (
                <>
                  {n.categoryName(fall.c.category_id)} <b>{formatBP(fall.bp, { sign: true, whole: true })}</b>
                </>
              )}
            </span>
          )}
        </Card>
      )
    }
    case 'investments': {
      const inv = y.investments!
      const best = inv.accounts[0]
      return (
        <Card label={ui.reports.year.investTitle}>
          <div className={`st-huge ${inv.gain >= 0 ? 'up' : 'neg'}`}>{formatCents(inv.gain, { sign: true, currency: true, cents: 'none' })}</div>
          <p className="st-txt">{ui.reports.story.investLead(formatBP(inv.return_bp, { sign: true }))}</p>
          <div className="st-box">
            <div className="l">{ui.reports.story.paidIn}</div>
            <div className="v">{eur(inv.paid_in)}</div>
          </div>
          {best && (
            <div className="st-box">
              <div className="l">{ui.reports.story.bestAccount}</div>
              <div className="v small">
                {n.accountName(best.account_id)} · {formatBP(best.return_bp, { sign: true })}
              </div>
            </div>
          )}
          <p className="st-txt small">{ui.reports.story.netWorth(eur(y.net_worth.start), eur(y.net_worth.end))}</p>
        </Card>
      )
    }
    case 'recurring': {
      const share = formatBP(s.expenses > 0 ? Math.round((y.recurring.total / s.expenses) * 10000) : null, { whole: true })
      return (
        <Card label={ui.reports.year.recurringTitle}>
          <div className="st-huge mid">{eur(y.recurring.total)}</div>
          <p className="st-txt">{ui.reports.story.recurringLead(y.recurring.series.length, share)}</p>
          <div className="st-list">
            {y.recurring.series.slice(0, 3).map((r, i) => (
              <div className="st-li" key={r.series_id}>
                <span className="st-n">{i + 1}</span>
                <span className="st-name">{n.seriesName(r.series_id)}</span>
                <b>{eur(r.total)}</b>
              </div>
            ))}
          </div>
          {y.recurring.new.length > 0 && (
            <span className="st-tag">
              {ui.reports.year.newIn(year)}: {y.recurring.new.map(n.seriesName).join(', ')}
            </span>
          )}
        </Card>
      )
    }
    case 'budgets': {
      const items = y.budgets.items
      const kept = items.filter((b) => b.over === 0).length
      return (
        <Card label={ui.reports.year.budgetsTitle}>
          <div className="st-huge mid">{ui.reports.year.kept(kept, items.length)}</div>
          <p className="st-txt">{ui.reports.story.budgetsLead}</p>
          <div className="st-list">
            {items.filter((b) => b.over > 0).map((b) => (
              <div className="st-li" key={b.budget_id}>
                <span className="st-name">{n.budgetName(b.budget_id)}</span>
                <b className="r">{b.periods === 1 ? ui.reports.year.over : ui.reports.year.overIn(b.over, b.periods, n.budgetPeriod(b.budget_id))}</b>
              </div>
            ))}
          </div>
          {kept === items.length && <p className="st-txt">{ui.reports.story.allKept}</p>}
        </Card>
      )
    }
    case 'numbers': {
      const top = y.movements.top_merchants[0]
      const items = y.budgets.items
      return (
        <Card label={ui.reports.story.numbers(year)}>
          <div className="st-box first">
            <div className="l">{ui.reports.story.entered}</div>
            <div className="v">{y.movements.count.toLocaleString(ui.format.locale)}</div>
          </div>
          {top && (
            <div className="st-box">
              <div className="l">{ui.reports.story.topMerchant}</div>
              <div className="v small">
                {n.merchantName(top.merchant_id)} · {ui.reports.year.times(top.count)}
              </div>
            </div>
          )}
          {y.recurring.series.length > 0 && (
            <div className="st-box">
              <div className="l">{ui.reports.story.recurring}</div>
              <div className="v small">{eur(y.recurring.total)}</div>
            </div>
          )}
          {items.length > 0 && (
            <div className="st-box">
              <div className="l">{ui.reports.story.budgets}</div>
              <div className="v small">{ui.reports.year.kept(items.filter((b) => b.over === 0).length, items.length)}</div>
            </div>
          )}
          {y.cashback !== 0 && (
            <div className="st-box">
              <div className="l">{ui.reports.year.cashback}</div>
              <div className="v small up">{formatCents(y.cashback, { sign: true, currency: true, cents: 'none' })}</div>
            </div>
          )}
          <button type="button" className="st-link" onClick={onReports}>
            {ui.reports.story.openReports(year)} <ArrowRight />
          </button>
        </Card>
      )
    }
  }
}

/** The story of a year (frame 78B): full screen on the phone, a window on a
 * computer; the right of a card goes on, the left goes back. */
export function YearStory({ year, onClose }: { year: number; onClose: () => void }) {
  const q = useYearReview(String(year))
  const y = q.data
  const phone = usePhone()
  const navigate = useNavigate()
  const [at, setAt] = useState(0)
  const cards = y ? storyCards(y) : []
  const last = cards.length - 1
  const forward = () => (at >= last ? onClose() : setAt(at + 1))
  const back = () => setAt(Math.max(0, at - 1))
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
      else if (e.key === 'ArrowRight') forward()
      else if (e.key === 'ArrowLeft') back()
      else return
      e.preventDefault()
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  })
  const reports = () => {
    onClose()
    navigate(`/resoconti?tab=year&year=${year}`)
  }
  return (
    <div className="scrim story-scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="story" role="dialog" aria-modal="true" aria-label={ui.reports.story.notice(String(year))}>
        <div className="st-seg">
          {cards.map((c, i) => (
            <i key={c} className={i <= at ? 'on' : ''} />
          ))}
        </div>
        <button type="button" className="st-close" aria-label={ui.actions.close} onClick={onClose}>
          <X />
        </button>
        <button type="button" className="st-zone prev" aria-label={ui.reports.story.prev} onClick={back} />
        <button type="button" className="st-zone next" aria-label={ui.reports.story.next} onClick={forward} />
        <div className="st-body">{y && cards[at] && <Cards card={cards[at]} y={y} onReports={reports} />}</div>
        {at < last && <div className="st-hint">{phone ? ui.reports.story.hintTouch : ui.reports.story.hintKeys}</div>}
      </div>
    </div>
  )
}

/** The notice on Panoramica (frame 78B, card 1): it opens the story. */
export function YearStoryNotice({ year, onOpen, onHide }: { year: number; onOpen: () => void; onHide: () => void }) {
  return (
    <div className="hero st-notice">
      <button type="button" className="st-notice-open" onClick={onOpen}>
        <span className="st-notice-ic">
          <Sparkles />
        </span>
        <span>
          <b>{ui.reports.story.notice(String(year))}</b>
          <small>{ui.reports.story.noticeSub}</small>
        </span>
      </button>
      <button type="button" className="st-notice-x" aria-label={ui.reports.story.hide} title={ui.reports.story.hide} onClick={onHide}>
        <X />
      </button>
    </div>
  )
}

/** Panoramica's notice and the story it opens, from 15 December to 31
 * January, unless hidden for that year or with the amounts hidden. */
export function OverviewYearStory() {
  const year = storyYear(today())
  const hidden = usePrivate()
  const [gone, setGone] = useState(() => year !== null && noticeHidden(year))
  const [open, setOpen] = useState(false)
  if (year === null || hidden) return null
  return (
    <>
      {!gone && (
        <YearStoryNotice
          year={year}
          onOpen={() => setOpen(true)}
          onHide={() => {
            hideNotice(year)
            setGone(true)
          }}
        />
      )}
      {open && <YearStory year={year} onClose={() => setOpen(false)} />}
    </>
  )
}
