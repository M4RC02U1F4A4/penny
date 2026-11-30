import { useState, type FormEvent, type ReactNode } from 'react'
import { Download, KeyRound, Plus, SunMoon, User as UserIcon, Users } from 'lucide-react'
import { ApiError } from '../api/client'
import { useMe, useRegistration, useTokens, useUsers, useWrite, writes } from '../api/queries'
import type { User } from '../api/types'
import { avatarColor } from '../components/Shell'
import { errorText, it } from '../i18n/it'
import { daysBetween, formatDayMonth, today } from '../lib/dates'
import { Page } from './panels'
import '../styles/settings.css'

type Section = 'profile' | 'users' | 'api' | 'data' | 'appearance'

function ago(stamp: string | null | undefined): string | null {
  if (!stamp) return null
  const d = stamp.slice(0, 10)
  const n = daysBetween(d, today())
  if (n <= 0) return it.time.today
  if (n === 1) return it.time.yesterday
  return it.time.daysAgo(n)
}

function UserRow({ u, me }: { u: User; me: User }) {
  const update = useWrite(writes.updateUser)
  const [err, setErr] = useState<string | null>(null)
  const name = u.display_name || u.username
  const value = u.disabled ? 'disabled' : u.role
  return (
    <div className="set-row">
      <div className="av" style={{ background: avatarColor(u.username) }}>
        {name.charAt(0).toUpperCase()}
      </div>
      <div className="set-main">
        <b>{name}</b>
        <small>
          {u.email || u.username} · {u.id === me.id ? it.settings.you : u.last_login_at ? it.settings.lastLogin(ago(u.last_login_at)!) : it.settings.neverLogged}
        </small>
        {err && <small className="down">{err}</small>}
      </div>
      {u.id === me.id ? (
        <span className="btn">{it.settings.admin}</span>
      ) : (
        <select
          className="btn"
          aria-label={it.settings.role}
          value={value}
          onChange={(e) => {
            const v = e.target.value
            setErr(null)
            update.mutate(
              { id: u.id, ...(v === 'disabled' ? { disabled: true } : { role: v, disabled: false }) },
              { onError: (x) => setErr(errorText(x instanceof ApiError ? x.code : undefined)) },
            )
          }}
        >
          <option value="admin">{it.settings.admin}</option>
          <option value="user">{it.settings.user}</option>
          <option value="disabled">{it.settings.disabled}</option>
        </select>
      )}
    </div>
  )
}

function NewUserForm({ onDone }: { onDone: () => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState('user')
  const [err, setErr] = useState<string | null>(null)
  const create = useWrite(writes.createUser)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    create.mutate({ username, password, role }, { onSuccess: onDone, onError: (x) => setErr(errorText(x instanceof ApiError ? x.code : undefined)) })
  }
  return (
    <form className="set-form" onSubmit={submit}>
      <input className="input" placeholder={it.settings.username} value={username} onChange={(e) => setUsername(e.target.value)} autoFocus />
      <input className="input" type="password" placeholder={it.settings.password} value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" />
      <select className="input" value={role} onChange={(e) => setRole(e.target.value)} aria-label={it.settings.role}>
        <option value="user">{it.settings.user}</option>
        <option value="admin">{it.settings.admin}</option>
      </select>
      <button type="submit" className="btn dark" disabled={create.isPending}>
        {it.actions.save}
      </button>
      {err && <span className="field-error">{err}</span>}
    </form>
  )
}

function UsersCard({ me }: { me: User }) {
  const users = useUsers(true).data ?? []
  const reg = useRegistration(true).data
  const setReg = useWrite(writes.setRegistration)
  const [adding, setAdding] = useState(false)
  return (
    <section className="card set-card" id="utenti">
      <div className="set-hd">
        <div>
          <h2>{it.settings.usersTitle}</h2>
          <p className="muted">{it.settings.usersHelp}</p>
        </div>
        <button type="button" className="btn dark" onClick={() => setAdding(!adding)}>
          <Plus />
          {it.settings.newUser}
        </button>
      </div>
      {adding && <NewUserForm onDone={() => setAdding(false)} />}
      {users.map((u) => (
        <UserRow key={u.id} u={u} me={me} />
      ))}
      <div className="set-row tinted">
        <span className="muted set-main">{it.settings.registration}</span>
        <select className="btn" value={reg?.open ? 'on' : 'off'} onChange={(e) => setReg.mutate(e.target.value === 'on')} aria-label={it.settings.registration}>
          <option value="off">{it.settings.regOff}</option>
          <option value="on">{it.settings.regOn}</option>
        </select>
      </div>
    </section>
  )
}

function ApiCard() {
  const tokens = useTokens().data ?? []
  const create = useWrite(writes.createToken)
  const revoke = useWrite(writes.deleteToken)
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  const [scope, setScope] = useState('read')
  const [shown, setShown] = useState<string | null>(null)
  const [copied, setCopied] = useState(false)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    create.mutate(
      { name, scope },
      {
        onSuccess: (t) => {
          setShown(t.token)
          setAdding(false)
          setName('')
        },
      },
    )
  }
  return (
    <section className="card set-card" id="api">
      <div className="set-hd">
        <div>
          <h2>{it.settings.api}</h2>
          <p className="muted">{it.settings.apiHelp}</p>
        </div>
        <button type="button" className="btn" onClick={() => setAdding(!adding)}>
          <Plus />
          {it.settings.newToken}
        </button>
      </div>
      {adding && (
        <form className="set-form" onSubmit={submit}>
          <input className="input" placeholder={it.settings.tokenName} value={name} onChange={(e) => setName(e.target.value)} autoFocus required />
          <select className="input" value={scope} onChange={(e) => setScope(e.target.value)} aria-label={it.settings.tokenScope}>
            <option value="read">{it.settings.readOnly}</option>
            <option value="read-write">{it.settings.readWrite}</option>
          </select>
          <button type="submit" className="btn dark" disabled={create.isPending}>
            {it.actions.save}
          </button>
        </form>
      )}
      {shown && (
        <div className="set-row token-shown">
          <code>{shown}</code>
          <button
            type="button"
            className="btn"
            onClick={() => {
              void navigator.clipboard?.writeText(shown)
              setCopied(true)
            }}
          >
            {copied ? it.actions.copied : it.actions.copy}
          </button>
          <button type="button" className="btn ghost" onClick={() => setShown(null)}>
            {it.actions.close}
          </button>
          <small className="muted">{it.settings.tokenShownOnce}</small>
        </div>
      )}
      {tokens.map((t) => (
        <div className="set-row" key={t.id}>
          <KeyRound className="faint key" />
          <div className="set-main">
            <b>{t.name}</b>
            <small>
              {it.settings.created(formatDayMonth(t.created_at.slice(0, 10), Number(today().slice(0, 4))))} ·{' '}
              {t.last_used_at ? it.settings.used(ago(t.last_used_at)!) : it.settings.neverUsed}
            </small>
          </div>
          <code className="hint">{t.hint}</code>
          <span className={`tag ${t.scope === 'read-write' ? 'blue' : ''}`}>{t.scope === 'read-write' ? it.settings.readWrite : it.settings.readOnly}</span>
          <button type="button" className="btn ghost" onClick={() => window.confirm(it.form.confirmDelete) && revoke.mutate(t.id)}>
            {it.settings.revoke}
          </button>
        </div>
      ))}
    </section>
  )
}

export function SettingsPage() {
  const me = useMe().data
  const admin = me?.role === 'admin'
  const [section, setSection] = useState<Section>(admin ? 'users' : 'api')
  const item = (s: Section, icon: ReactNode, label: string, extra?: string) => (
    <button type="button" className={section === s ? 'on' : ''} onClick={() => setSection(s)}>
      {icon}
      {label}
      {extra && <span className="k">{extra}</span>}
    </button>
  )
  return (
    <Page title={it.settings.title}>
      <div className="set-layout">
        <nav className="set-nav">
          {item('profile', <UserIcon />, it.settings.profile)}
          {admin && item('users', <Users />, it.settings.users, it.settings.adminOnly)}
          {item('api', <KeyRound />, it.settings.api)}
          {item('data', <Download />, it.settings.importExport)}
          {item('appearance', <SunMoon />, it.settings.appearance)}
          <p className="faint">{it.settings.dataNote}</p>
        </nav>
        <div className="set-content">
          {(section === 'users' || section === 'api') && me && (
            <>
              {admin && <UsersCard me={me} />}
              <ApiCard />
            </>
          )}
          {(section === 'profile' || section === 'data' || section === 'appearance') && <div className="card empty">{it.settings.notDrawn}</div>}
        </div>
      </div>
    </Page>
  )
}
