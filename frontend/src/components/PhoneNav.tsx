import { useRef, useState, type CSSProperties, type ReactNode, type RefObject, type TouchEvent } from 'react'
import { NavLink, useNavigate } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { ArrowLeftRight, ChartPie, ChevronRight, HandCoins, LayoutDashboard, Menu, Plus, Repeat, SlidersHorizontal, Store, Tag, Target, TrendingUp, X } from 'lucide-react'
import { ApiError, post } from '../api/client'
import { useAccounts, useCategories, useMe, useMerchants, useOwed, useReviewCount, useVersion } from '../api/queries'
import type { Account } from '../api/types'
import { ui } from '../i18n'
import { formatCents } from '../lib/money'
import { showError } from '../lib/notice'
import { forgetThisDevice } from '../lib/push'
import { announce } from '../lib/session'
import { BalanceWithChange, useLast30Days } from './AccountChange'
import { Icon } from './Icon'
import { LoadError } from './LoadError'
import { Avatar } from './Avatar'

export function useLogout() {
  const qc = useQueryClient()
  return async () => {
    // First this browser stops receiving the user's notifications, while
    // the session can still remove the device (issue #218): best effort,
    // a failure or no connection never keeps anyone signed in.
    await forgetThisDevice(true)
    try {
      await post('/auth/logout')
    } catch (x) {
      // The session may still be open: say so rather than reload as if out.
      // A 401 means it had already ended.
      if (!(x instanceof ApiError && x.status === 401)) {
        showError(x)
        return
      }
    }
    announce('signed-out')
    qc.clear()
    window.location.assign('/')
  }
}

function AccountItem({ a, onGo, bp }: { a: Account; onGo: (to: string) => void; bp: number | null | undefined }) {
  return (
    <button type="button" className="sheet-row" onClick={() => onGo(`/conti/${a.id}`)}>
      <span className="ic sq" style={{ '--c': a.color } as CSSProperties}>
        <Icon name={a.icon} />
      </span>
      <span className="sheet-label">{a.name}</span>
      <BalanceWithChange a={a} bp={bp} />
    </button>
  )
}

/** How far a sheet must be dragged down to close (issue #132). */
const SWIPE_CLOSE_PX = 80

/** Drag a sheet down to close it, as its handle promises: from anywhere on
 * it while it is scrolled to the top, so a drag inside a long list scrolls
 * the list first. Let go short of the threshold and it springs back. A
 * panel (issue #162) scrolls in its body, given as scroller; a drag that
 * starts on a field is the field's. */
export function useSwipeDown(onClose: () => void, scroller?: RefObject<HTMLElement | null>) {
  const start = useRef<number | null>(null)
  const [dy, setDy] = useState(0)
  return {
    style: dy > 0 ? { transform: `translateY(${dy}px)`, transition: 'none' } : undefined,
    onTouchStart(e: TouchEvent<HTMLElement>) {
      const onField = e.target instanceof Element && !!e.target.closest('input, textarea, select, [contenteditable="true"]')
      const top = (scroller?.current ?? e.currentTarget).scrollTop <= 0
      start.current = top && !onField ? e.touches[0]!.clientY : null
    },
    onTouchMove(e: TouchEvent<HTMLElement>) {
      if (start.current === null) return
      setDy(Math.max(0, e.touches[0]!.clientY - start.current))
    },
    onTouchEnd() {
      if (start.current !== null && dy > SWIPE_CLOSE_PX) onClose()
      start.current = null
      setDy(0)
    },
  }
}

/** The secondary actions of a page's ··· on a phone (frame T3, issue #165):
 * a sheet from the bottom like Altro, closed by a pick, the ×, the scrim
 * or a drag down. */
export function ActionSheet({ title, actions, onClose }: { title: ReactNode; actions: { label: string; onClick: () => void }[]; onClose: () => void }) {
  const swipe = useSwipeDown(onClose)
  return (
    <div className="scrim sheet-scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="sheet" role="dialog" aria-modal="true" aria-label={ui.actions.more} {...swipe} onTouchCancel={swipe.onTouchEnd}>
        <div className="sheet-handle" />
        <div className="sheet-hd">
          <h2>{title}</h2>
          <button type="button" className="icon-btn round" aria-label={ui.actions.close} onClick={onClose}>
            <X />
          </button>
        </div>
        <div className="sheet-card">
          {actions.map((a) => (
            <button type="button" key={a.label} className="sheet-row" onClick={() => { onClose(); a.onClick() }}>
              <span className="sheet-label">{a.label}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}

/** "Altro" (frame 18b): what the bottom bar has no room for. */
function MoreSheet({ onClose, onNewAccount }: { onClose: () => void; onNewAccount: () => void }) {
  const navigate = useNavigate()
  const accountsQ = useAccounts()
  const accounts = accountsQ.data ?? []
  const categories = useCategories().data?.length
  const merchants = useMerchants().data?.length
  const owed = useOwed().data?.items.reduce((n, i) => n + i.amount, 0) ?? 0
  const me = useMe().data
  const logout = useLogout()
  const changes = useLast30Days()
  const version = useVersion()
  const swipe = useSwipeDown(onClose)
  const go = (to: string) => {
    navigate(to)
    onClose()
  }
  const row = (to: string, icon: ReactNode, label: string, extra?: ReactNode) => (
    <button type="button" className="sheet-row" onClick={() => go(to)}>
      {icon}
      <span className="sheet-label">{label}</span>
      {extra !== undefined && <span className="faint">{extra}</span>}
      <ChevronRight className="faint" />
    </button>
  )
  const group = (label: string, list: Account[]) =>
    list.length > 0 && (
      <>
        <div className="sheet-grp">
          <span>{label}</span>
          <span className="num">{formatCents(list.reduce((s, a) => s + a.balance, 0))}</span>
        </div>
        {list.map((a) => (
          <AccountItem key={a.id} a={a} onGo={go} bp={changes?.get(a.id)} />
        ))}
      </>
    )
  const name = me?.display_name || me?.username || ''
  return (
    <div className="scrim sheet-scrim" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="sheet" role="dialog" aria-modal="true" aria-label={ui.phone.more} {...swipe} onTouchCancel={swipe.onTouchEnd}>
        <div className="sheet-handle" />
        <div className="sheet-hd">
          <h2>{ui.phone.more}</h2>
          <button type="button" className="icon-btn round" aria-label={ui.actions.close} onClick={onClose}>
            <X />
          </button>
        </div>
        <div className="sheet-card">
          {row('/da-ricevere', <HandCoins />, ui.owed.title, owed > 0 ? <span className="num">{formatCents(owed)}</span> : undefined)}
          {row('/ricorrenze', <Repeat />, ui.nav.recurring)}
          {row('/budget', <Target />, ui.nav.budget)}
          {row('/investimenti', <TrendingUp />, ui.nav.investments)}
          {row('/categorie', <Tag />, ui.nav.categories, categories)}
          {row('/esercenti', <Store />, ui.nav.merchants, merchants)}
        </div>
        <div className="sheet-sec">
          {ui.nav.accounts}
          <button type="button" className="icon-btn" aria-label={ui.nav.newAccount} onClick={() => { onClose(); onNewAccount() }}>
            <Plus />
          </button>
        </div>
        <div className="sheet-card">
          {accountsQ.isError && <LoadError error={accountsQ.error} />}
          {group(ui.nav.cash, accounts.filter((a) => a.kind === 'cash'))}
          {group(ui.nav.investmentsGroup, accounts.filter((a) => a.kind === 'investment'))}
        </div>
        <div className="sheet-card">
          {row('/impostazioni', <SlidersHorizontal />, ui.nav.settings)}
          {me && (
            <div className="sheet-row">
              <Avatar me={me} />
              <span className="sheet-label">
                <b>{name}</b>
                <small className="muted">{me.email || me.username}</small>
              </span>
              <button type="button" className="link-btn danger-text" onClick={() => void logout()}>
                {ui.login.logout}
              </button>
            </div>
          )}
        </div>
        {version && (
          <div className="sheet-version">
            <img className="logo" src="/logo.png" alt="" />
            <span>{ui.app}</span>
            <span className="ver num">{version}</span>
          </div>
        )}
      </div>
    </div>
  )
}

/** The bottom bar of the phone layout (frames 18–21). */
export function PhoneNav({ onNew, onNewAccount }: { onNew: () => void; onNewAccount: () => void }) {
  const [more, setMore] = useState(false)
  const review = useReviewCount().data ?? 0
  const tab = (to: string, icon: ReactNode, label: string, badge?: number) => (
    <NavLink to={to} end={to === '/'} className="pn-tab">
      <span className="pn-icon">
        {icon}
        {!!badge && <i className="pn-badge">{badge}</i>}
      </span>
      {label}
    </NavLink>
  )
  return (
    <>
      <nav className="phone-nav" aria-label={ui.phone.nav}>
        {tab('/', <LayoutDashboard />, ui.nav.overview)}
        {tab('/movimenti', <ArrowLeftRight />, ui.nav.transactions, review)}
        <button type="button" className="pn-plus" aria-label={ui.actions.newTransaction} onClick={onNew}>
          <Plus />
        </button>
        {tab('/resoconti', <ChartPie />, ui.nav.reports)}
        <button type="button" className="pn-tab" onClick={() => setMore(true)}>
          <span className="pn-icon">
            <Menu />
          </span>
          {ui.phone.more}
        </button>
      </nav>
      {more && <MoreSheet onClose={() => setMore(false)} onNewAccount={onNewAccount} />}
    </>
  )
}
