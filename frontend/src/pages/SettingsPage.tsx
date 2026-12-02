import { useEffect, useRef, useState, type DragEvent, type FormEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Bell, Copy, Download, KeyRound, Lock, Plus, SunMoon, Trash2, TriangleAlert, Upload, User as UserIcon, Users } from 'lucide-react'
import { ApiError, api, del, get, patch, post } from '../api/client'
import { useAccounts, useCategories, useEvents, useMe, useMerchants, useRegistration, useSeries, useTokens, useTransactions, useUsers, useWrite, writes } from '../api/queries'
import type { Token, User } from '../api/types'
import { useConfirm } from '../components/Confirm'
import { LoadError } from '../components/LoadError'
import { Modal } from '../components/Modal'
import { avatarColor } from '../components/Shell'
import { LANGUAGES, dictionary, errorText, fieldText, formErrorText, formatSample, language, ui, type Lang } from '../i18n'
import { daysBetween, formatDayMonth, today } from '../lib/dates'
import { downloadFile } from '../lib/download'
import { showError } from '../lib/notice'
import { currentSubscription, deviceLabel, disablePush, enablePush, pushSupported } from '../lib/push'
import { ACCENTS, loadAccent, saveAccent, type Accent } from '../lib/accent'
import { loadTheme, saveTheme, type Theme } from '../lib/theme'
import { Page } from './panels'
import '../styles/settings.css'
import { Avatar } from '../components/Avatar'
import { AvatarDialog } from './AvatarDialog'

type Section = 'profile' | 'users' | 'api' | 'data' | 'appearance' | 'notifications'

function ago(stamp: string | null | undefined): string | null {
  if (!stamp) return null
  const n = daysBetween(stamp.slice(0, 10), today())
  if (n <= 0) return ui.time.today
  if (n === 1) return ui.time.yesterday
  return ui.time.daysAgo(n)
}

function Card({ title, help, action, danger, children, footer }: {
  title: string
  help?: ReactNode
  action?: ReactNode
  danger?: boolean
  children?: ReactNode
  footer?: ReactNode
}) {
  return (
    <section className={`card set-card ${danger ? 'danger-card' : ''}`}>
      <div className="set-hd">
        <div>
          <h2>{title}</h2>
          {help && <p className="muted">{help}</p>}
        </div>
        {action}
      </div>
      {children}
      {footer && <div className="set-ft">{footer}</div>}
    </section>
  )
}

/* Profilo (frame 11) */

function ProfileSection({ me }: { me: User }) {
  const ask = useConfirm()
  const qc = useQueryClient()
  const [displayName, setDisplayName] = useState(me.display_name)
  const [email, setEmail] = useState(me.email)
  const [saved, setSaved] = useState(false)
  const [profileErr, setProfileErr] = useState<ApiError | null>(null)
  const [cur, setCur] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const [pwMsg, setPwMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const [delPw, setDelPw] = useState('')
  const [delErr, setDelErr] = useState<string | null>(null)
  // A picture picked opens the dialog that centres it (issue #183).
  const [picked, setPicked] = useState<File | null>(null)
  const removeAvatar = async () => {
    if (!(await ask({ title: ui.confirm.avatar, body: ui.confirm.avatarBody, action: ui.settings.avatarRemove }))) return
    await del('/me/avatar')
    await qc.invalidateQueries({ queryKey: ['me'] })
  }
  const saveProfile = async (e: FormEvent) => {
    e.preventDefault()
    setProfileErr(null)
    try {
      await patch('/me', { display_name: displayName, email })
      await qc.invalidateQueries({ queryKey: ['me'] })
      setSaved(true)
    } catch (x) {
      setProfileErr(x instanceof ApiError ? x : new ApiError(0, 'fallback', ''))
    }
  }
  // Frame 27: ticked by default, for a change made because of a theft.
  const [revokeTokens, setRevokeTokens] = useState(true)
  const changePassword = async (e: FormEvent) => {
    e.preventDefault()
    if (next !== repeat) return setPwMsg({ ok: false, text: ui.settings.mismatch })
    try {
      await post('/me/password', { current_password: cur, new_password: next, revoke_tokens: revokeTokens })
      setCur('')
      setNext('')
      setRepeat('')
      setPwMsg({ ok: true, text: ui.settings.passwordChanged })
    } catch (x) {
      const err = x instanceof ApiError ? x : new ApiError(0, 'fallback', '')
      setPwMsg({ ok: false, text: err.fieldCode('new_password') ? fieldText(err.fieldCode('new_password')) : errorText(err.code) })
    }
  }
  const deleteAccount = async (e: FormEvent) => {
    e.preventDefault()
    if (!(await ask({ title: ui.confirm.me, body: ui.confirm.meBody }))) return
    try {
      await api('DELETE', '/me', { password: delPw })
      // /me now answers 401: the login page comes back and the data goes (App).
      await qc.invalidateQueries({ queryKey: ['me'] })
    } catch (x) {
      setDelErr(errorText(x instanceof ApiError ? x.code : undefined))
    }
  }
  return (
    <>
      <form onSubmit={saveProfile}>
        <Card
          title={ui.settings.profile}
          help={ui.settings.profileHelp}
          footer={
            <>
              <span className="muted small">{profileErr ? errorText(profileErr.code) : saved ? ui.settings.saved : ui.settings.sessionOnly}</span>
              <button type="submit" className="btn dark">
                {ui.settings.saveProfile}
              </button>
            </>
          }
        >
          <div className="set-body avatar-row">
            <Avatar me={me} className="big" />
            <div>
              <div className="btns">
                <label className="btn dark">
                  {me.avatar_at ? ui.settings.avatarChange : ui.settings.avatarAdd}
                  <input type="file" accept="image/jpeg,image/png,image/webp" onChange={(e) => { setPicked(e.target.files?.[0] ?? null); e.target.value = '' }} />
                </label>
                {me.avatar_at && (
                  <button type="button" className="link-btn danger-text" onClick={() => void removeAvatar()}>
                    {ui.settings.avatarRemove}
                  </button>
                )}
              </div>
              <span className="faint small">{ui.settings.avatarNote}</span>
            </div>
          </div>
          {picked && <AvatarDialog file={picked} onClose={() => setPicked(null)} />}
          <div className="set-body grid2">
            <div className="field">
              <label htmlFor="p-name">{ui.settings.displayName}</label>
              <input id="p-name" className="input" value={displayName} onChange={(e) => { setDisplayName(e.target.value); setSaved(false) }} />
            </div>
            <div className="field">
              <label htmlFor="p-email">{ui.settings.email}</label>
              <input id="p-email" className="input" type="email" value={email} onChange={(e) => { setEmail(e.target.value); setSaved(false) }} />
              {profileErr?.fieldCode('email') && <span className="field-error">{fieldText(profileErr.fieldCode('email'))}</span>}
            </div>
            <div className="field">
              <span className="label">{ui.settings.username}</span>
              <span className="input readonly">
                <Lock />
                {me.username}
              </span>
              <span className="faint small">{ui.settings.usernameNote}</span>
            </div>
            <div className="field">
              <span className="label">{ui.settings.role}</span>
              <span className="input readonly">{me.role === 'admin' ? ui.settings.admin : ui.settings.user}</span>
            </div>
          </div>
        </Card>
      </form>
      <form onSubmit={changePassword}>
        <Card
          title={ui.settings.passwordTitle}
          help={ui.settings.passwordHelp}
          footer={
            <>
              <span className={`small ${pwMsg?.ok ? 'up' : 'down'}`}>{pwMsg?.text}</span>
              <button type="submit" className="btn dark">
                {ui.settings.changePassword}
              </button>
            </>
          }
        >
          <div className="set-body grid3">
            <div className="field">
              <label htmlFor="pw-cur">{ui.settings.currentPassword}</label>
              <input id="pw-cur" className="input" type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} />
            </div>
            <div className="field">
              <label htmlFor="pw-new">{ui.settings.newPassword}</label>
              <input id="pw-new" className="input" type="password" autoComplete="new-password" placeholder={ui.login.minLength} value={next} onChange={(e) => setNext(e.target.value)} />
            </div>
            <div className="field">
              <label htmlFor="pw-rep">{ui.settings.repeatPassword}</label>
              <input id="pw-rep" className="input" type="password" autoComplete="new-password" placeholder={ui.login.minLength} value={repeat} onChange={(e) => setRepeat(e.target.value)} />
            </div>
          </div>
          <label className="check-row">
            <input type="checkbox" checked={revokeTokens} onChange={(e) => setRevokeTokens(e.target.checked)} />
            <span>
              {ui.settings.revokeTokens}
              <small>{ui.settings.revokeTokensHelp}</small>
            </span>
          </label>
        </Card>
      </form>
      <form onSubmit={deleteAccount}>
        <Card title={ui.settings.deleteTitle} help={ui.settings.deleteHelp} danger>
          <div className="set-body del-row">
            <div className="field">
              <label htmlFor="del-pw">{ui.settings.deleteConfirm}</label>
              <input id="del-pw" className="input" type="password" autoComplete="current-password" placeholder={ui.settings.password} value={delPw} onChange={(e) => setDelPw(e.target.value)} />
              {delErr && <span className="field-error">{delErr}</span>}
            </div>
            <button type="submit" className="btn solid-danger" disabled={!delPw}>
              <Trash2 />
              {ui.settings.deleteButton}
            </button>
          </div>
        </Card>
      </form>
    </>
  )
}

/* Utenti (frame 6, new user from frame 14) */

/** Frame 27: the one-time code for a user to choose a new password, shown
 * once to the administrator, who never learns the password. */
function ResetCodeDialog({ u, code, onClose }: { u: User; code: string; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  const name = u.display_name || u.username
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
    } catch {
      // No clipboard (plain http): select the code so it can be copied by hand.
      const range = document.createRange()
      if (ref.current) range.selectNodeContents(ref.current)
      window.getSelection()?.removeAllRanges()
      window.getSelection()?.addRange(range)
    }
  }
  return (
    <Modal
      title={ui.settings.resetTitle(name)}
      icon={<KeyRound />}
      onClose={onClose}
      footer={
        <>
          <button type="button" className="btn" onClick={copy}>
            <Copy />
            {copied ? ui.actions.copied : ui.settings.copyCode}
          </button>
          <button type="button" className="btn dark" onClick={onClose}>
            {ui.settings.done}
          </button>
        </>
      }
    >
      <p className="muted small">{ui.settings.resetHelp(name)}</p>
      <div className="reset-code" ref={ref}>
        {code}
      </div>
      <div className="note-box">{ui.settings.resetNote(name)}</div>
    </Modal>
  )
}

function UserRow({ u, me }: { u: User; me: User }) {
  const update = useWrite(writes.updateUser)
  const ask = useConfirm()
  const [err, setErr] = useState<string | null>(null)
  const [code, setCode] = useState<string | null>(null)
  const name = u.display_name || u.username
  const newCode = async () => {
    setErr(null)
    try {
      const r = await post<{ code: string }>(`/users/${u.id}/reset-code`)
      setCode(r.code)
    } catch (x) {
      setErr(errorText(x instanceof ApiError ? x.code : undefined))
    }
  }
  return (
    <div className="set-row stack">
      <div className="av" style={{ background: avatarColor(u.username) }}>
        {name.charAt(0).toUpperCase()}
      </div>
      <div className="set-main">
        <b>{name}</b>
        <small>
          {u.email || u.username} · {u.id === me.id ? ui.settings.you : u.last_login_at ? ui.settings.lastLogin(ago(u.last_login_at)!) : ui.settings.neverLogged}
        </small>
        {err && <small className="down">{err}</small>}
      </div>
      {u.id !== me.id && (
        <button type="button" className="btn" onClick={newCode} title={ui.settings.resetPassword}>
          <KeyRound />
          <span className="d-only">{ui.settings.resetPassword}</span>
        </button>
      )}
      {code && <ResetCodeDialog u={u} code={code} onClose={() => setCode(null)} />}
      {u.id === me.id ? (
        <span className="btn">{ui.settings.admin}</span>
      ) : (
        <select
          className="btn"
          aria-label={ui.settings.role}
          value={u.disabled ? 'disabled' : u.role}
          onChange={async (e) => {
            const v = e.target.value
            setErr(null)
            if (v === 'disabled' && !(await ask({ title: ui.confirm.disableUser(name), body: ui.confirm.disableUserBody, action: ui.confirm.disable, icon: 'user' }))) return
            update.mutate({ id: u.id, ...(v === 'disabled' ? { disabled: true } : { role: v as User['role'], disabled: false }) }, { onError: (x) => setErr(errorText(x instanceof ApiError ? x.code : undefined)) })
          }}
        >
          <option value="admin">{ui.settings.admin}</option>
          <option value="user">{ui.settings.user}</option>
          <option value="disabled">{ui.settings.disabled}</option>
        </select>
      )}
    </div>
  )
}

function NewUserDialog({ onClose }: { onClose: () => void }) {
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<User['role']>('user')
  const [error, setError] = useState<ApiError | null>(null)
  const create = useWrite(writes.createUser)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    create.mutate(
      { username: username.trim(), display_name: displayName.trim() || undefined, email: email.trim() || undefined, password, role },
      { onSuccess: onClose, onError: (x) => setError(x instanceof ApiError ? x : new ApiError(0, 'fallback', '')) },
    )
  }
  const err = (f: string) => (error?.fieldCode(f) ? fieldText(error.fieldCode(f)) : undefined)
  return (
    <form onSubmit={submit} noValidate>
      <Modal
        title={ui.settings.newUser}
        icon={<UserIcon />}
        onClose={onClose}
        footer={
          <>
            <button type="button" className="btn" onClick={onClose}>
              {ui.actions.cancel}
            </button>
            <button type="submit" className="btn dark" disabled={create.isPending}>
              {ui.settings.createUser}
            </button>
          </>
        }
      >
        {formErrorText(error, ['username', 'email', 'password']) && <div className="form-error">{formErrorText(error, ['username', 'email', 'password'])}</div>}
        <div className="row2">
          <div className="field">
            <label htmlFor="u-name">{ui.settings.username}</label>
            <input id="u-name" className="input" value={username} onChange={(e) => setUsername(e.target.value)} autoFocus />
            {err('username') && <span className="field-error">{err('username')}</span>}
          </div>
          <div className="field">
            <label htmlFor="u-display">{ui.settings.displayName}</label>
            <input id="u-display" className="input" value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
          </div>
        </div>
        <div className="field">
          <label htmlFor="u-email">{ui.settings.email}</label>
          <input id="u-email" className="input" type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
          {err('email') && <span className="field-error">{err('email')}</span>}
        </div>
        <div className="row2">
          <div className="field">
            <label htmlFor="u-pw">{ui.settings.tempPassword}</label>
            <input id="u-pw" className="input" type="password" autoComplete="new-password" value={password} onChange={(e) => setPassword(e.target.value)} />
            {err('password') && <span className="field-error">{err('password')}</span>}
          </div>
          <div className="field">
            <label htmlFor="u-role">{ui.settings.role}</label>
            <select id="u-role" className="input" value={role} onChange={(e) => setRole(e.target.value as User['role'])}>
              <option value="user">{ui.settings.user}</option>
              <option value="admin">{ui.settings.admin}</option>
            </select>
          </div>
        </div>
        <p className="muted small">{ui.settings.newUserNote}</p>
      </Modal>
    </form>
  )
}

function UsersCard({ me }: { me: User }) {
  const usersQ = useUsers(true)
  const users = usersQ.data ?? []
  const reg = useRegistration(true).data
  const setReg = useWrite(writes.setRegistration)
  const [adding, setAdding] = useState(false)
  return (
    <Card
      title={ui.settings.usersTitle}
      help={ui.settings.usersHelp}
      action={
        <button type="button" className="btn dark" onClick={() => setAdding(true)}>
          <Plus />
          {ui.settings.newUser}
        </button>
      }
    >
      {adding && <NewUserDialog onClose={() => setAdding(false)} />}
      {usersQ.isError && <LoadError error={usersQ.error} />}
      {users.map((u) => (
        <UserRow key={u.id} u={u} me={me} />
      ))}
      <div className="set-row tinted">
        <span className="muted set-main">{ui.settings.registration}</span>
        <select className="btn" value={reg?.open ? 'on' : 'off'} onChange={(e) => setReg.mutate(e.target.value === 'on')} aria-label={ui.settings.registration}>
          <option value="off">{ui.settings.regOff}</option>
          <option value="on">{ui.settings.regOn}</option>
        </select>
      </div>
    </Card>
  )
}

/* Accesso alle API (frame 6, token shown once from frame 14) */

function TokenDialog({ token, onClose }: { token: Token & { token: string }; onClose: () => void }) {
  const [copied, setCopied] = useState(false)
  const code = useRef<HTMLElement>(null)
  return (
    <Modal
      title={ui.settings.tokenCreated}
      icon={<KeyRound />}
      onClose={onClose}
      footer={
        <button type="button" className="btn dark" onClick={onClose}>
          {ui.settings.done}
        </button>
      }
    >
      <div className="kv">
        <span>{ui.settings.tokenName}</span>
        <b>{token.name}</b>
      </div>
      <div className="kv">
        <span>{ui.settings.tokenScopeLabel}</span>
        <b className={token.scope === 'read-write' ? 'blue-text' : ''}>{token.scope === 'read-write' ? ui.settings.readWrite : ui.settings.readOnly}</b>
      </div>
      <div className="token-box">
        <code ref={code}>{token.token}</code>
        <button
          type="button"
          className="btn"
          onClick={async () => {
            try {
              if (!navigator.clipboard) throw new Error('no clipboard')
              await navigator.clipboard.writeText(token.token)
              setCopied(true)
            } catch {
              // Not copied (plain http, permission refused): select the
              // token so it can be copied by hand.
              setCopied(false)
              if (code.current) window.getSelection()?.selectAllChildren(code.current)
            }
          }}
        >
          <Copy />
          {copied ? ui.actions.copied : ui.actions.copy}
        </button>
      </div>
      <div className="warn">
        <TriangleAlert />
        {ui.settings.tokenShownOnce}
      </div>
      <p className="muted small">
        {ui.settings.tokenUsage} <code className="hint">Authorization: Bearer pny_…</code>
        {ui.settings.tokenUsage2}
      </p>
    </Modal>
  )
}

function ApiCard() {
  const tokensQ = useTokens()
  const tokens = tokensQ.data ?? []
  const create = useWrite(writes.createToken)
  const revoke = useWrite(writes.deleteToken)
  const ask = useConfirm()
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  const [scope, setScope] = useState<Token['scope']>('read')
  const [shown, setShown] = useState<(Token & { token: string }) | null>(null)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    create.mutate({ name: name.trim(), scope }, { onSuccess: (t) => { setShown(t); setAdding(false); setName('') } })
  }
  return (
    <Card
      title={ui.settings.api}
      help={
        <>
          {ui.settings.apiHelp} <Link to="/impostazioni/api" className="link-blue">{ui.settings.apiDocs}</Link>
        </>
      }
      action={
        <button type="button" className="btn" onClick={() => setAdding(!adding)}>
          <Plus />
          {ui.settings.newToken}
        </button>
      }
    >
      {shown && <TokenDialog token={shown} onClose={() => setShown(null)} />}
      {adding && (
        <form className="set-form" onSubmit={submit}>
          <input className="input" placeholder={ui.settings.tokenName} value={name} onChange={(e) => setName(e.target.value)} autoFocus required />
          <select className="input" value={scope} onChange={(e) => setScope(e.target.value as Token['scope'])} aria-label={ui.settings.tokenScope}>
            <option value="read">{ui.settings.readOnly}</option>
            <option value="read-write">{ui.settings.readWrite}</option>
          </select>
          <button type="submit" className="btn dark" disabled={create.isPending || !name.trim()}>
            {ui.actions.save}
          </button>
        </form>
      )}
      {tokensQ.isError && <LoadError error={tokensQ.error} />}
      {tokens.map((t) => (
        <div className="set-row stack" key={t.id}>
          <KeyRound className="faint key" />
          <div className="set-main">
            <b>{t.name}</b>
            <small>
              {ui.settings.created(formatDayMonth(t.created_at.slice(0, 10), Number(today().slice(0, 4))))} · {t.last_used_at ? ui.settings.used(ago(t.last_used_at)!) : ui.settings.neverUsed}
            </small>
          </div>
          <code className="hint">{t.hint}</code>
          <span className={`tag ${t.scope === 'read-write' ? 'blue' : ''}`}>{t.scope === 'read-write' ? ui.settings.readWrite : ui.settings.readOnly}</span>
          <button type="button" className="btn ghost" onClick={async () =>
              (await ask({ title: ui.confirm.token(t.name), body: ui.confirm.tokenBody, action: ui.settings.revoke, icon: 'revoke' })) && revoke.mutate(t.id)
            }>
            {ui.settings.revoke}
          </button>
        </div>
      ))}
    </Card>
  )
}

/* Importa ed esporta (frame 12) */

function DataSection() {
  const qc = useQueryClient()
  const accountList = useAccounts(true).data
  const merchantList = useMerchants().data
  const seriesList = useSeries().data
  const eventList = useEvents(true).data
  const categoryList = useCategories().data
  const movements = useTransactions({}, 1).data?.pages[0]?.totals.count
  const accounts = accountList ?? []
  const merchants = merchantList ?? []
  const series = seriesList ?? []
  const own = (categoryList ?? []).filter((c) => !c.system_key)
  const empty = accounts.length === 0 && merchants.length === 0 && series.length === 0 && own.length === 0 && (eventList ?? []).length === 0
  const [message, setMessage] = useState<{ ok: boolean; text: string } | null>(null)
  const [dragging, setDragging] = useState(false)
  const file = useRef<HTMLInputElement>(null)
  const fileName = `penny-export-${today()}.json`

  const downloadExport = async () => {
    try {
      const fresh = await get<unknown>('/export')
      downloadFile(fileName, new Blob([JSON.stringify(fresh)], { type: 'application/json' }))
    } catch (x) {
      showError(x)
    }
  }
  const importFile = async (f: File) => {
    setMessage(null)
    let body: unknown
    try {
      body = JSON.parse(await f.text())
    } catch {
      return setMessage({ ok: false, text: ui.settings.notJSON })
    }
    try {
      const res = await post<{ transactions: number }>('/import', body)
      await qc.invalidateQueries()
      setMessage({ ok: true, text: ui.settings.imported(res.transactions) })
    } catch (x) {
      const err = x instanceof ApiError ? x : new ApiError(0, 'fallback', '')
      setMessage({ ok: false, text: err.fields[0] ? `${errorText(err.code)} (${err.fields[0].field}: ${fieldText(err.fields[0].code)})` : errorText(err.code) })
    }
  }
  const drop = (e: DragEvent) => {
    e.preventDefault()
    setDragging(false)
    const f = e.dataTransfer.files[0]
    if (f && empty) void importFile(f)
  }
  // What the export holds, from the lists already here and the movements'
  // count; the export itself is fetched only to download it.
  const counts = (
    [
      ['accounts', accountList?.length],
      ['transactions', movements],
      ['categories', categoryList?.length],
      ['merchants', merchantList?.length],
      ['series', seriesList?.length],
    ] as const
  ).filter((c): c is readonly [typeof c[0], number] => c[1] !== undefined)

  return (
    <>
      <Card title={ui.settings.exportTitle} help={ui.settings.exportHelp}>
        <div className="set-body">
          <div className="chips">
            {counts.map(([k, n]) => (
              <span className="tag" key={k}>
                {n.toLocaleString(ui.format.locale)} {ui.settings.counts[k]}
              </span>
            ))}
          </div>
          <div className="export-row">
            <button type="button" className="btn dark" onClick={() => void downloadExport()}>
              <Download />
              {ui.settings.exportButton}
            </button>
            <code className="hint">{fileName}</code>
          </div>
          <span className="faint small">{ui.settings.exportNote}</span>
        </div>
      </Card>
      <Card title={ui.settings.importTitle} help={ui.settings.importHelp}>
        <div className="set-body">
          {!empty && (
            <div className="warn">
              <TriangleAlert />
              {ui.settings.importClosed}
            </div>
          )}
          {message && <div className={message.ok ? 'ok-box' : 'form-error'}>{message.text}</div>}
          <button
            type="button"
            className={`dropzone ${dragging ? 'over' : ''}`}
            disabled={!empty}
            onDragOver={(e) => { e.preventDefault(); setDragging(true) }}
            onDragLeave={() => setDragging(false)}
            onDrop={drop}
            onClick={() => file.current?.click()}
          >
            <Upload />
            <b>{ui.settings.dropHere}</b>
            <small>{ui.settings.orPick}</small>
          </button>
          <input ref={file} type="file" accept=".json,application/json" hidden onChange={(e) => e.target.files?.[0] && void importFile(e.target.files[0])} />
        </div>
      </Card>
      <Card title={ui.settings.otherTitle} help={ui.settings.otherHelp}>
        <div className="set-body">
          <Link to="/impostazioni/api" className="link-blue">
            {ui.settings.apiDocs}
          </Link>
        </div>
      </Card>
    </>
  )
}

/* Aspetto (frame 14) */

function AppearanceSection() {
  const [theme, setTheme] = useState<Theme>(loadTheme())
  const [accent, setAccent] = useState<Accent>(loadAccent())
  const pick = (t: Theme) => {
    setTheme(t)
    saveTheme(t)
  }
  const pickAccent = (a: Accent) => {
    setAccent(a)
    saveAccent(a)
  }
  return (
    <>
      <Card title={ui.settings.appearanceTitle}>
        <div className="set-body themes">
          {(['light', 'dark', 'system'] as const).map((t) => (
            <label key={t} className={`theme-opt ${theme === t ? 'on' : ''}`}>
              <input type="radio" name="theme" checked={theme === t} onChange={() => pick(t)} />
              <span className="theme-text">
                {ui.settings.themes[t]}
                {t === 'system' && <small>{ui.settings.systemHelp}</small>}
              </span>
              <span className={`theme-swatch ${t}`} />
            </label>
          ))}
          <span className="faint small">{ui.settings.browserOnly}</span>
        </div>
      </Card>
      {/* Frame 55: the swatch shows the accent's strong colour on its lilac. */}
      <Card title={ui.settings.accentTitle} help={ui.settings.accentHelp}>
        <div className="set-body accents">
          {ACCENTS.map((a) => (
            <label key={a} className={`accent-opt ${accent === a ? 'on' : ''}`} data-accent={a}>
              <input type="radio" name="accent" checked={accent === a} onChange={() => pickAccent(a)} />
              <span className="accent-dot" />
              {ui.settings.accents[a]}
            </label>
          ))}
        </div>
      </Card>
    </>
  )
}

/** The language of the interface (frame 48, variant A, issue #154): saved on
 * the account and applied at once. Each language is named in itself, with
 * how a date and an amount read in it. */
function LanguageCard() {
  const qc = useQueryClient()
  const [error, setError] = useState<string | null>(null)
  const pick = async (code: Lang) => {
    setError(null)
    try {
      qc.setQueryData(['me'], await patch<User>('/me', { language: code }))
    } catch (x) {
      setError(errorText(x instanceof ApiError ? x.code : undefined))
    }
  }
  return (
    <Card title={ui.settings.languageTitle} help={ui.settings.languageHelp}>
      <div className="set-body themes">
        {LANGUAGES.map((l) => (
          <label key={l.code} className={`theme-opt ${language === l.code ? 'on' : ''}`} lang={l.code}>
            <input type="radio" name="language" checked={language === l.code} onChange={() => void pick(l.code)} />
            <span className="theme-text">{l.name}</span>
            <span className="lang-sample num">{formatSample(dictionary(l.code))}</span>
          </label>
        ))}
        <span className={error ? 'form-error' : 'faint small'}>{error ?? ui.settings.languageNote}</span>
      </div>
    </Card>
  )
}

/* Notifiche (frame 50, issue #156): this device on or off, the others
   that receive them, and the kinds the account wants. */

type Device = { id: string; endpoint: string; label: string; created_at: string }

function NotificationsSection({ me }: { me: User }) {
  const qc = useQueryClient()
  const ask = useConfirm()
  const devices = useQuery({ queryKey: ['push', 'subscriptions'], queryFn: () => get<{ items: Device[] }>('/push/subscriptions').then((r) => r.items) })
  const [here, setHere] = useState<string | null | undefined>(undefined)
  const [state, setState] = useState<'idle' | 'busy' | 'denied' | 'unsupported' | 'failed'>(pushSupported() ? 'idle' : 'unsupported')
  useEffect(() => {
    void currentSubscription().then((s) => setHere(s?.endpoint ?? null))
  }, [])
  const list = devices.data ?? []
  const mine = list.find((d) => d.endpoint === here)
  const refresh = async () => {
    setHere((await currentSubscription())?.endpoint ?? null)
    await qc.invalidateQueries({ queryKey: ['push', 'subscriptions'] })
  }
  const enable = async () => {
    setState('busy')
    try {
      const [browser, os] = deviceLabel(navigator.userAgent)
      const r = await enablePush(ui.settings.notifDevice(browser, os), language)
      setState(r === 'ok' ? 'idle' : r)
    } catch {
      setState('failed')
    }
    await refresh()
  }
  const disable = async (d?: Device) => {
    setState('busy')
    try {
      if (!d || d.endpoint === here) await disablePush(d?.id ?? mine?.id)
      else await del(`/push/subscriptions/${d.id}`)
      setState('idle')
    } catch {
      setState('failed')
    }
    await refresh()
  }
  const toggle = async (kind: 'due' | 'over' | 'pace', on: boolean) => {
    qc.setQueryData(['me'], await patch<User>('/me', { notifications: { [kind]: on } }))
  }
  const since = (d: Device) => ui.settings.notifSince(formatDayMonth(d.created_at.slice(0, 10), Number(today().slice(0, 4))), d.label)
  const kinds = [
    ['due', ui.settings.notifDue, ui.settings.notifDueHelp],
    ['over', ui.settings.notifOver, ui.settings.notifOverHelp],
    ['pace', ui.settings.notifPace, ui.settings.notifPaceHelp],
  ] as const
  return (
    <Card title={ui.settings.notifTitle} help={ui.settings.notifHelp} footer={<span className="faint small">{ui.settings.notifNote}</span>}>
      <div className="set-body">
        {mine ? (
          <div className="notif-dev">
            <span className="dot on" />
            <div>
              <b>{ui.settings.notifThisDevice}</b>
              <small>{ui.settings.notifActive(mine.label)}</small>
            </div>
            <button type="button" className="btn" disabled={state === 'busy'} onClick={() => void disable(mine)}>
              {ui.settings.notifDisable}
            </button>
          </div>
        ) : state === 'unsupported' ? (
          <p className="faint small">{ui.settings.notifUnsupported}</p>
        ) : (
          <div className="notif-dev">
            <span className="dot" />
            <div>
              <b>{ui.settings.notifThisDevice}</b>
              {state === 'denied' && <small className="field-error">{ui.settings.notifDenied}</small>}
              {state === 'failed' && <small className="field-error">{ui.settings.notifFailed}</small>}
            </div>
            <button type="button" className="btn dark" disabled={state === 'busy' || here === undefined} onClick={() => void enable()}>
              {ui.settings.notifEnable}
            </button>
          </div>
        )}
        {list
          .filter((d) => d.endpoint !== here)
          .map((d) => (
            <div key={d.id} className="notif-dev">
              <span className="dot on" />
              <div>
                <b>{d.label || ui.settings.notifThisDevice}</b>
                <small>{since(d)}</small>
              </div>
              <button type="button" className="btn" disabled={state === 'busy'} onClick={async () =>
                (await ask({ title: ui.confirm.device(d.label || ui.settings.notifThisDevice), body: ui.confirm.deviceBody, action: ui.settings.notifRemove, icon: 'device' })) && void disable(d)
              }>
                {ui.settings.notifRemove}
              </button>
            </div>
          ))}
      </div>
      <div className="set-body notif-kinds">
        {kinds.map(([kind, title, help]) => (
          <label key={kind} className="notif-kind">
            <span>
              <b>{title}</b>
              <small>{help}</small>
            </span>
            <input type="checkbox" role="switch" className="switch" checked={me.notifications[kind]} onChange={(e) => void toggle(kind, e.target.checked)} />
          </label>
        ))}
      </div>
    </Card>
  )
}

export function SettingsPage() {
  const me = useMe().data
  const admin = me?.role === 'admin'
  const [section, setSection] = useState<Section>('profile')
  const item = (s: Section, icon: ReactNode, label: string, extra?: string) => (
    <button type="button" className={section === s ? 'on' : ''} onClick={() => setSection(s)}>
      {icon}
      {label}
      {extra && <span className="k">{extra}</span>}
    </button>
  )
  return (
    <Page title={ui.settings.title} phone={{}}>
      <div className="set-layout">
        <nav className="set-nav">
          {item('profile', <UserIcon />, ui.settings.profile)}
          {admin && item('users', <Users />, ui.settings.users, ui.settings.adminOnly)}
          {item('api', <KeyRound />, ui.settings.api)}
          {item('data', <Download />, ui.settings.importExport)}
          {item('appearance', <SunMoon />, ui.settings.appearance)}
          {item('notifications', <Bell />, ui.settings.notifNav)}
          <p className="faint">{ui.settings.dataNote}</p>
        </nav>
        <div className="set-content">
          {me && section === 'profile' && <ProfileSection me={me} />}
          {me && section === 'users' && admin && (
            <>
              <UsersCard me={me} />
              <ApiCard />
            </>
          )}
          {section === 'api' && <ApiCard />}
          {section === 'data' && <DataSection />}
          {me && section === 'notifications' && <NotificationsSection me={me} />}
          {section === 'appearance' && (
            <>
              <AppearanceSection />
              <LanguageCard />
            </>
          )}
        </div>
      </div>
    </Page>
  )
}

