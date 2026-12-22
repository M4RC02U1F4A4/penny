import { useEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { NavLink, useNavigate } from 'react-router'
import { ArrowLeftRight, ChartPie, ChevronLeft, Ellipsis, Eye, EyeOff, HandCoins, LayoutDashboard, LogOut, Plus, Repeat, Search, Store, Tag, Target, TrendingUp, X } from 'lucide-react'
import { ActionSheet, useLogout, useSwipeDown } from './PhoneNav'
import { usePhone } from '../lib/usePhone'
import { useAccounts, useBudgetReport, useCategories, useMe, useMerchants, useOwed, useReviewCount, useVersion } from '../api/queries'
import type { Account } from '../api/types'
import { ui } from '../i18n'
import { formatCents } from '../lib/money'
import { savePrivate, usePrivate } from '../lib/privacy'
import { BalanceWithChange, useLast30Days } from './AccountChange'
import { Icon } from './Icon'
import { LoadError } from './LoadError'
import { Avatar } from './Avatar'

const AVATAR_COLORS = ['#1570ef', '#db2777', '#059669', '#7c3aed', '#d97706', '#0d9488']

export function avatarColor(name: string): string {
  let h = 0
  for (const ch of name) h = (h * 31 + ch.charCodeAt(0)) >>> 0
  return AVATAR_COLORS[h % AVATAR_COLORS.length]!
}

function AccountRow({ a, bp }: { a: Account; bp: number | null | undefined }) {
  return (
    <NavLink to={`/conti/${a.id}`} className="acc">
      <span className="ic sq" style={{ '--c': a.color } as CSSProperties}>
        <Icon name={a.icon} />
      </span>
      <span className="acc-name">{a.name}</span>
      <BalanceWithChange a={a} bp={bp} />
    </NavLink>
  )
}

function Group({ label, accounts }: { label: string; accounts: Account[] }) {
  const changes = useLast30Days()
  if (accounts.length === 0) return null
  const total = accounts.reduce((s, a) => s + a.balance, 0)
  return (
    <>
      <div className="grp">
        <span>{label}</span>
        <span className="num">{formatCents(total)}</span>
      </div>
      {accounts.map((a) => (
        <AccountRow key={a.id} a={a} bp={changes?.get(a.id)} />
      ))}
    </>
  )
}

export function Sidebar({ onNewAccount }: { onNewAccount?: () => void }) {
  const me = useMe().data
  const logout = useLogout()
  const version = useVersion()
  const accountsQ = useAccounts()
  const accounts = accountsQ.data ?? []
  const review = useReviewCount().data ?? 0
  const over = useBudgetReport().data?.filter((b) => b.left < 0).length ?? 0
  const categories = useCategories().data?.length
  const merchants = useMerchants().data?.length
  // Da ricevere (issue #200) is in the sidebar while someone owes something.
  const owed = useOwed().data?.items.length ?? 0
  const name = me?.display_name || me?.username || ''
  const link = (to: string, icon: ReactNode, label: string, extra?: ReactNode, badge?: { title: string; over?: boolean }) => (
    <NavLink to={to} end={to === '/'}>
      {icon}
      {label}
      {extra !== undefined && (
        <span className={`k num ${badge ? 'badge' : ''} ${badge?.over ? 'over' : ''}`} title={badge?.title}>
          {extra}
        </span>
      )}
    </NavLink>
  )
  return (
    <aside className="sidebar">
      <div className="brand">
        <img className="logo" src="/logo.png" alt="" />
        <b>{ui.app}</b>
        {version && <span className="ver num">{version}</span>}
      </div>
      <nav className="nav">
        {/* The order of the D3 sidebar (issue #171); the counts are pills. */}
        {link('/', <LayoutDashboard />, ui.nav.overview)}
        {link('/movimenti', <ArrowLeftRight />, ui.nav.transactions, review > 0 ? review : undefined, { title: ui.nav.toReview(review) })}
        {link('/budget', <Target />, ui.nav.budget, over > 0 ? over : undefined, { title: ui.nav.overBudgets(over), over: true })}
        {link('/investimenti', <TrendingUp />, ui.nav.investments)}
        {link('/resoconti', <ChartPie />, ui.nav.reports)}
        {link('/ricorrenze', <Repeat />, ui.nav.recurring)}
        {owed > 0 && link('/da-ricevere', <HandCoins />, ui.owed.title)}
      </nav>
      <div className="sec">
        {ui.nav.accounts}
        <button type="button" className="icon-btn" aria-label={ui.nav.newAccount} onClick={onNewAccount}>
          <Plus />
        </button>
      </div>
      <div className="accounts">
        {accountsQ.isError && <LoadError error={accountsQ.error} />}
        <Group label={ui.nav.cash} accounts={accounts.filter((a) => a.kind === 'cash')} />
        <Group label={ui.nav.investmentsGroup} accounts={accounts.filter((a) => a.kind === 'investment')} />
      </div>
      <div className="sec">{ui.nav.organise}</div>
      <nav className="nav">
        {link('/categorie', <Tag />, ui.nav.categories, categories)}
        {link('/esercenti', <Store />, ui.nav.merchants, merchants)}
      </nav>
      <div className="foot">
        {me && (
          <div className="me">
            {/* The profile opens Impostazioni (issue #168). */}
            <NavLink to="/impostazioni" className="me-link" aria-label={ui.nav.settings} title={ui.nav.settings}>
              <Avatar me={me} />
              <div className="me-text">
                <b>{name}</b>
                <small>{me.email || me.username}</small>
              </div>
            </NavLink>
            <button type="button" className="icon-btn me-out" aria-label={ui.login.logout} title={ui.login.logout} onClick={() => void logout()}>
              <LogOut />
            </button>
          </div>
        )}
      </div>
    </aside>
  )
}

/** The eye of the top bar: blurs every amount on screen. */
function PrivacyToggle({ className = 'btn privacy-btn' }: { className?: string }) {
  const on = usePrivate()
  const label = on ? ui.privacy.show : ui.privacy.hide
  return (
    <button type="button" className={className} aria-pressed={on} aria-label={label} title={label}
      onClick={() => savePrivate(!on)}>
      {on ? <EyeOff /> : <Eye />}
    </button>
  )
}

/** An action of a phone header: its words, read by a screen reader and
 * shown in the ··· sheet. */
export interface PhoneAction {
  label: string
  onClick: () => void
}

/** The header of a page on a phone (Doop T0–T4, issue #165): the title on
 * one line with at most three round buttons in a fixed order (the eye, ···
 * for the secondary actions, + for the main one), a back button on a
 * subpage, then the period bar and the search when the page has them. */
export interface PhoneHeader {
  title?: ReactNode
  back?: string
  subtitle?: ReactNode
  primary?: PhoneAction
  more?: PhoneAction[]
  period?: ReactNode
  search?: ReactNode
}

function PhoneTop({ title, back, subtitle, primary, more, period, search }: PhoneHeader & { title: ReactNode }) {
  const navigate = useNavigate()
  const [sheet, setSheet] = useState(false)
  return (
    <div className="mh">
      <div className={`mh-row ${back ? 'of-sub' : ''}`}>
        {back && (
          <button type="button" className="mh-ic" aria-label={ui.actions.back} onClick={() => (window.history.length > 1 ? navigate(-1) : navigate(back))}>
            <ChevronLeft />
          </button>
        )}
        <h1 className="mh-title">{title}</h1>
        <div className="mh-acts">
          <PrivacyToggle className="mh-ic mh-eye" />
          {more && more.length > 0 && (
            <button type="button" className="mh-ic" aria-label={ui.actions.more} onClick={() => setSheet(true)}>
              <Ellipsis />
            </button>
          )}
          {primary && (
            <button type="button" className="mh-ic primary" aria-label={primary.label} title={primary.label} onClick={primary.onClick}>
              <Plus />
            </button>
          )}
        </div>
      </div>
      {subtitle && <div className={`mh-sub ${back ? 'indent' : ''}`}>{subtitle}</div>}
      {period}
      {search && <div className="mh-search">{search}</div>}
      {sheet && more && <ActionSheet title={title} actions={more} onClose={() => setSheet(false)} />}
    </div>
  )
}

export function TopBar({ title, children, phone }: { title: ReactNode; children?: ReactNode; phone?: PhoneHeader }) {
  const isPhone = usePhone()
  if (isPhone && phone) {
    return (
      <header className="top mh-top">
        <PhoneTop {...phone} title={phone.title ?? title} />
      </header>
    )
  }
  return (
    <header className="top">
      <h1>{title}</h1>
      {children}
      <PrivacyToggle />
    </header>
  )
}

/** "/" typed outside a field focuses the input. */
function useSlashFocus(ref: RefObject<HTMLInputElement | null>, on: boolean) {
  useEffect(() => {
    if (!on) return
    const key = (e: KeyboardEvent) => {
      if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return
      const t = e.target as HTMLElement | null
      if (t && (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))) return
      e.preventDefault()
      ref.current?.focus()
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [ref, on])
}

/** The search box of the top bar: it opens Movimenti with the text. */
export function SearchBox({ placeholder = ui.actions.search, value, onChange }: { placeholder?: string; value?: string; onChange?: (v: string) => void }) {
  const navigate = useNavigate()
  const input = useRef<HTMLInputElement>(null)
  useSlashFocus(input, !onChange)
  return (
    <label className={onChange ? 'btn search' : 'btn search global'}>
      <Search />
      <input
        ref={input}
        className="search-input"
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange?.(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !onChange) navigate(`/movimenti?q=${encodeURIComponent((e.target as HTMLInputElement).value)}`)
        }}
      />
      {!onChange && <kbd>/</kbd>}
    </label>
  )
}

export function Panel({ title, icon, action, onClose, children, footer }: {
  title: ReactNode
  icon?: ReactNode
  /** A button of the header, before the close one. */
  action?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
}) {
  // On a phone a panel takes the screen and, like the Altro sheet, closes
  // by dragging it down (issue #162).
  const phone = usePhone()
  const body = useRef<HTMLDivElement>(null)
  const swipe = useSwipeDown(onClose, body)
  usePanelEscape(onClose)
  return (
    <section className="panel" aria-label={typeof title === 'string' ? title : undefined} {...(phone ? { ...swipe, onTouchCancel: swipe.onTouchEnd } : {})}>
      {phone && <div className="sheet-handle panel-handle" aria-hidden />}
      <div className="panel-hd">
        {icon}
        <h2>{title}</h2>
        {action}
        <button type="button" className="icon-btn" aria-label={ui.actions.close} onClick={onClose}>
          <X />
        </button>
      </div>
      <div className="panel-body" ref={body}>
        {children}
      </div>
      {footer && <div className="panel-ft">{footer}</div>}
    </section>
  )
}

/** Escape closes the panel (issue #234), unless something over it took the
 * key first: a menu inside it, or a dialog over the page. */
function usePanelEscape(onClose: () => void) {
  const close = useRef(onClose)
  useEffect(() => {
    close.current = onClose
  })
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('.scrim')) return
      close.current()
    }
    document.addEventListener('keydown', key)
    return () => document.removeEventListener('keydown', key)
  }, [])
}
