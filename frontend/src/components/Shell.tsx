import { useEffect, useRef, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { NavLink, useNavigate } from 'react-router'
import { ArrowLeftRight, ChartPie, Eye, EyeOff, LayoutDashboard, LogOut, Plus, Repeat, Search, SlidersHorizontal, Store, Tag, Target, TrendingUp, X } from 'lucide-react'
import { useLogout } from './PhoneNav'
import { useAccounts, useBudgetReport, useCategories, useMe, useMerchants, useReviewCount } from '../api/queries'
import type { Account } from '../api/types'
import { it } from '../i18n/it'
import { formatCents } from '../lib/money'
import { savePrivate, usePrivate } from '../lib/privacy'
import { BalanceWithChange, useLast30Days } from './AccountChange'
import { Icon } from './Icon'
import { LoadError } from './LoadError'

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
  const accountsQ = useAccounts()
  const accounts = accountsQ.data ?? []
  const review = useReviewCount().data ?? 0
  const over = useBudgetReport().data?.filter((b) => b.left < 0).length ?? 0
  const categories = useCategories().data?.length
  const merchants = useMerchants().data?.length
  const name = me?.display_name || me?.username || ''
  const link = (to: string, icon: ReactNode, label: string, extra?: ReactNode) => (
    <NavLink to={to} end={to === '/'}>
      {icon}
      {label}
      {extra !== undefined && <span className="k">{extra}</span>}
    </NavLink>
  )
  return (
    <aside className="sidebar">
      <div className="brand">
        <img className="logo" src="/logo.png" alt="" />
        <b>{it.app}</b>
      </div>
      <nav className="nav">
        {link('/', <LayoutDashboard />, it.nav.overview)}
        {link('/movimenti', <ArrowLeftRight />, it.nav.transactions, review > 0 ? it.nav.toReview(review) : undefined)}
        {link('/ricorrenze', <Repeat />, it.nav.recurring)}
        {link('/budget', <Target />, it.nav.budget, over > 0 ? <span className="down">{it.nav.overBudgets(over)}</span> : undefined)}
        {link('/resoconti', <ChartPie />, it.nav.reports)}
        {link('/investimenti', <TrendingUp />, it.nav.investments)}
      </nav>
      <div className="sec">
        {it.nav.accounts}
        <button type="button" className="icon-btn" aria-label={it.nav.newAccount} onClick={onNewAccount}>
          <Plus />
        </button>
      </div>
      <div className="accounts">
        {accountsQ.isError && <LoadError error={accountsQ.error} />}
        <Group label={it.nav.cash} accounts={accounts.filter((a) => a.kind === 'cash')} />
        <Group label={it.nav.investmentsGroup} accounts={accounts.filter((a) => a.kind === 'investment')} />
      </div>
      <div className="sec">{it.nav.organise}</div>
      <nav className="nav">
        {link('/categorie', <Tag />, it.nav.categories, categories)}
        {link('/esercenti', <Store />, it.nav.merchants, merchants)}
      </nav>
      <div className="foot">
        <nav className="nav">{link('/impostazioni', <SlidersHorizontal />, it.nav.settings)}</nav>
        {me && (
          <div className="me">
            <div className="av" style={{ background: avatarColor(me.username) }}>
              {name.charAt(0).toUpperCase()}
            </div>
            <div className="me-text">
              <b>{name}</b>
              <small>{me.email || me.username}</small>
            </div>
            <button type="button" className="icon-btn me-out" aria-label={it.login.logout} title={it.login.logout} onClick={() => void logout()}>
              <LogOut />
            </button>
          </div>
        )}
      </div>
    </aside>
  )
}

/** The eye of the top bar: blurs every amount on screen. */
function PrivacyToggle() {
  const on = usePrivate()
  const label = on ? it.privacy.show : it.privacy.hide
  return (
    <button type="button" className="btn privacy-btn" aria-pressed={on} aria-label={label} title={label}
      onClick={() => savePrivate(!on)}>
      {on ? <EyeOff /> : <Eye />}
    </button>
  )
}

export function TopBar({ title, children }: { title: ReactNode; children?: ReactNode }) {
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
export function SearchBox({ placeholder = it.actions.search, value, onChange }: { placeholder?: string; value?: string; onChange?: (v: string) => void }) {
  const navigate = useNavigate()
  const input = useRef<HTMLInputElement>(null)
  useSlashFocus(input, !onChange)
  return (
    <label className={`btn search ${onChange ? "" : "global"}`}>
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

export function Panel({ title, icon, onClose, children, footer }: {
  title: ReactNode
  icon?: ReactNode
  onClose: () => void
  children: ReactNode
  footer?: ReactNode
}) {
  return (
    <section className="panel" aria-label={typeof title === 'string' ? title : undefined}>
      <div className="panel-hd">
        {icon}
        <h2>{title}</h2>
        <button type="button" className="icon-btn" aria-label={it.actions.close} onClick={onClose}>
          <X />
        </button>
      </div>
      <div className="panel-body">{children}</div>
      {footer && <div className="panel-ft">{footer}</div>}
    </section>
  )
}
