import { ChevronDown, ChevronRight, SlidersHorizontal, X } from 'lucide-react'
import type { BudgetEvent } from '../../api/types'
import { FilterMenu } from '../../components/FilterMenu'
import { ui } from '../../i18n'
import { cap } from '../../lib/dates'
import { formatCents, parseEuro } from '../../lib/money'
import { usePopover } from '../../lib/usePopover'

/** The filters behind «Altri filtri» (canvas frame 58, issue #181). The
 * amounts are as typed; amountCents reads them. */
export interface More {
  state: '' | 'draft' | 'review'
  event: string
  amountMin: string
  amountMax: string
  origin: '' | 'recurring' | 'manual'
  only: '' | 'cashback' | 'refunds'
}

export const noMore: More = { state: '', event: '', amountMin: '', amountMax: '', origin: '', only: '' }

/** A typed amount in cents, without sign; undefined when empty or not a
 * number. */
export function amountCents(text: string): number | undefined {
  const v = parseEuro(text)
  return v === null ? undefined : Math.abs(v)
}

/** How many of the filters are on; the amount counts once. */
export function moreCount(m: More, listOnly: boolean): number {
  return [listOnly && m.state, m.event, m.amountMin || m.amountMax, m.origin, listOnly && m.only].filter(Boolean).length
}

/** "da 50,00 €", "fino a 20,00 €", "20,00–50,00 €". */
export function amountLabel(min?: number, max?: number): string {
  const f = (v: number) => formatCents(v, { currency: true })
  if (min !== undefined && max !== undefined) return ui.filters.amountRange(formatCents(min), f(max))
  if (min !== undefined) return ui.filters.amountFrom(f(min))
  return max !== undefined ? ui.filters.amountTo(f(max)) : ''
}

function Seg<T extends string>({ value, options, onChange }: { value: T; options: [T, string][]; onChange: (v: T) => void }) {
  return (
    <div className="seg wide" role="group">
      {options.map(([v, l]) => (
        <button type="button" key={v} aria-pressed={value === v} onClick={() => onChange(v)}>
          {l}
        </button>
      ))}
    </div>
  )
}

/** The «Altri filtri» chip with its panel; listOnly shows Stato and
 * Cashback e rimborsi, which only the list follows. As a row of the
 * phone's «Filtri» sheet (issue #201) it leaves out Stato and Evento,
 * which have rows of their own there. */
export function MoreFilters({ value, onChange, events, listOnly, row }: { value: More; onChange: (m: More) => void; events: BudgetEvent[]; listOnly: boolean; row?: boolean }) {
  const { open, setOpen, ref } = usePopover()
  const n = row ? moreCount({ ...value, state: '', event: '' }, listOnly) : moreCount(value, listOnly)
  const set = <K extends keyof More>(k: K, v: More[K]) => onChange({ ...value, [k]: v })
  const title = row ? ui.filters.rest(listOnly) : ui.filters.more
  return (
    <div className="fmenu" ref={ref} onKeyDown={(e) => e.key === 'Escape' && setOpen(false)}>
      {row ? (
        <button type="button" className="frow" aria-expanded={open} onClick={() => setOpen(true)}>
          <span>{title}</span>
          <span className="frow-v">
            {n > 0 && <span className="fchip-n">{n}</span>}
            <ChevronRight />
          </span>
        </button>
      ) : (
        <span className="chip fchip" data-open={open || undefined}>
          <button type="button" className="fchip-open" aria-expanded={open} onClick={() => setOpen(!open)}>
            <SlidersHorizontal />
            {ui.filters.more}
            {n > 0 && <span className="fchip-n">{n}</span>}
            <ChevronDown />
          </button>
        </span>
      )}
      {open && (
        <>
          <div className="fmenu-scrim" onClick={() => setOpen(false)} />
          <div className="fmenu-pop more-pop">
            <b className="fmenu-title">{title}</b>
            {listOnly && !row && (
              <div className="more-f">
                <span className="label">{ui.tx.state}</span>
                <Seg value={value.state} onChange={(v) => set('state', v)} options={[['', cap(ui.tx.all)], ['draft', ui.filters.drafts], ['review', ui.filters.review]]} />
              </div>
            )}
            {!row && (
              <div className="more-f">
                <span className="label">{ui.filters.event}</span>
                <FilterMenu
                  label={ui.filters.event}
                  value={value.event}
                  onChange={(v) => set('event', v)}
                  placeholder={events.length > 6 ? ui.filters.searchEvent : undefined}
                  options={eventOptions(events)}
                />
              </div>
            )}
            <div className="more-f">
              <span className="label">{ui.form.amount}</span>
              <div className="more-two">
                <label className="input more-amt">
                  <span className="muted">{ui.filters.from}</span>
                  <input inputMode="decimal" value={value.amountMin} onChange={(e) => set('amountMin', e.target.value)} placeholder="0,00" />
                </label>
                <label className="input more-amt">
                  <span className="muted">{ui.filters.to}</span>
                  <input inputMode="decimal" value={value.amountMax} onChange={(e) => set('amountMax', e.target.value)} />
                </label>
              </div>
            </div>
            <div className="more-f">
              <span className="label">{ui.filters.origin}</span>
              <Seg value={value.origin} onChange={(v) => set('origin', v)} options={[['', cap(ui.tx.all)], ['recurring', ui.filters.recurring], ['manual', ui.filters.manual]]} />
            </div>
            {listOnly && (
              <div className="more-f">
                <span className="label">{ui.filters.extras}</span>
                <Seg value={value.only} onChange={(v) => set('only', v)} options={[['', cap(ui.tx.all)], ['cashback', ui.filters.onlyCashback], ['refunds', ui.filters.onlyRefunds]]} />
              </div>
            )}
            <div className="more-act">
              <button type="button" className="btn" onClick={() => onChange({ ...noMore })}>
                {ui.filters.reset}
              </button>
              <button type="button" className="btn dark" onClick={() => setOpen(false)}>
                {ui.filters.done}
              </button>
            </div>
          </div>
        </>
      )}
    </div>
  )
}

/** The choices of the Evento filter. */
export function eventOptions(events: BudgetEvent[]) {
  return [{ value: '', label: ui.filters.allEvents, pinned: true }, ...events.map((e) => ({ value: e.id, label: e.name, color: e.color }))]
}

/** The choices of the Stato filter. */
export function stateOptions() {
  return [
    { value: '', label: ui.tx.all, pinned: true },
    { value: 'draft', label: ui.filters.drafts },
    { value: 'review', label: ui.filters.review },
  ]
}

/** The active filters of the panel as dark chips, each with its ×. */
export function MoreChips({ value, onChange, events, listOnly }: { value: More; onChange: (m: More) => void; events: BudgetEvent[]; listOnly: boolean }) {
  const chips: [string, string, Partial<More>][] = []
  if (listOnly && value.state) chips.push(['state', `${ui.tx.state}: ${value.state === 'draft' ? ui.filters.drafts : ui.filters.review}`, { state: '' }])
  if (value.event) chips.push(['event', `${ui.filters.event}: ${events.find((e) => e.id === value.event)?.name ?? '—'}`, { event: '' }])
  const amount = amountLabel(amountCents(value.amountMin), amountCents(value.amountMax))
  if (amount) chips.push(['amount', `${ui.form.amount}: ${amount}`, { amountMin: '', amountMax: '' }])
  if (value.origin) chips.push(['origin', value.origin === 'recurring' ? ui.filters.recurring : ui.filters.manual, { origin: '' }])
  if (listOnly && value.only) chips.push(['only', value.only === 'cashback' ? ui.filters.onlyCashback : ui.filters.onlyRefunds, { only: '' }])
  return (
    <>
      {chips.map(([k, text, clear]) => (
        <span key={k} className="chip fchip set">
          <span className="fchip-open">{text}</span>
          <button type="button" className="fchip-x" aria-label={ui.filters.clear(text)} onClick={() => onChange({ ...value, ...clear })}>
            <X />
          </button>
        </span>
      ))}
    </>
  )
}
