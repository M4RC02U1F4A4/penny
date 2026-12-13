import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { CircleAlert, Eye, EyeOff } from 'lucide-react'
import { ApiError, post } from '../api/client'
import { dropUserData, useAuthConfig } from '../api/queries'
import { announce } from '../lib/session'
import { fieldText, formErrorText, ui } from '../i18n'
import '../styles/login.css'

type Mode = 'login' | 'register'

function PasswordInput({ id, value, onChange, placeholder, autoComplete }: {
  id: string
  value: string
  onChange: (v: string) => void
  placeholder?: string
  autoComplete: string
}) {
  const [shown, setShown] = useState(false)
  return (
    <div className="pw">
      <input id={id} className="input" type={shown ? 'text' : 'password'} value={value} onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder} autoComplete={autoComplete} />
      <button type="button" className="icon-btn" aria-label={shown ? ui.login.hide : ui.login.show} onClick={() => setShown(!shown)}>
        {shown ? <EyeOff /> : <Eye />}
      </button>
    </div>
  )
}

/** Frame 7: sign in, the first account of a new installation, or an account
 * of one with registration open. */
export function LoginPage() {
  const config = useAuthConfig().data
  const qc = useQueryClient()
  const [mode, setMode] = useState<Mode>('login')
  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  if (!config) return null

  const first = config.registration === 'first_user'
  const registering = first || mode === 'register'
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      if (registering) await post('/auth/register', { username: username.trim(), password, email: email.trim() || undefined })
      else await post('/auth/login', { username: username.trim(), password })
      // Nothing of a previous session may show, not even for a moment.
      dropUserData(qc)
      announce('signed-in')
      await qc.invalidateQueries({ queryKey: ['me'] })
    } catch (err) {
      setError(err instanceof ApiError ? err : new ApiError(0, 'fallback', ''))
    } finally {
      setBusy(false)
    }
  }
  const fieldErr = (f: string) => {
    const c = error?.fieldCode(f)
    return c ? fieldText(c) : undefined
  }
  const message = error?.code === 'unauthorized' ? ui.login.wrong : formErrorText(error, ['username', 'email', 'password'])
  const go = (m: Mode) => {
    setMode(m)
    setError(null)
  }

  return (
    <div className="login">
      <div className="login-brand">
        <img className="logo" src="/logo.png" alt="" />
        <b>{ui.app}</b>
      </div>
      <form className="card login-card" onSubmit={submit} noValidate>
        <h1>{first ? ui.login.firstTitle : registering ? ui.login.registerTitle : ui.login.title}</h1>
        {first && <p className="muted">{ui.login.firstHelp}</p>}
        {!first && registering && <p className="muted">{ui.login.registerHelp}</p>}
        <div className="field">
          <label htmlFor="l-user">{ui.settings.username}</label>
          <input id="l-user" className="input" value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus />
          {fieldErr('username') && <span className="field-error">{fieldErr('username')}</span>}
        </div>
        {registering && (
          <div className="field">
            <label htmlFor="l-email">{ui.settings.email}</label>
            <input id="l-email" className="input" type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" />
            {fieldErr('email') && <span className="field-error">{fieldErr('email')}</span>}
          </div>
        )}
        <div className="field">
          <label htmlFor="l-pw">{ui.settings.password}</label>
          <PasswordInput id="l-pw" value={password} onChange={setPassword} autoComplete={registering ? 'new-password' : 'current-password'}
            placeholder={registering && !first ? ui.login.minLength : undefined} />
          {first && !fieldErr('password') && <span className="faint small">{ui.login.minLength}.</span>}
          {fieldErr('password') && <span className="field-error">{fieldErr('password')}</span>}
        </div>
        {message && (
          <div className="form-error with-icon">
            <CircleAlert />
            {message}
          </div>
        )}
        <button type="submit" className="btn dark wide" disabled={busy}>
          {registering ? ui.login.create : ui.login.submit}
        </button>
        {first && <div className="note-box">{ui.login.firstNote}</div>}
      </form>
      <p className="login-foot muted">
        {first ? null : registering ? (
          <>
            {ui.login.haveAccount}{' '}
            <button type="button" className="link-btn" onClick={() => go('login')}>
              {ui.login.submit}
            </button>
          </>
        ) : config.registration === 'open' ? (
          <>
            {ui.login.noAccount}{' '}
            <button type="button" className="link-btn" onClick={() => go('register')}>
              {ui.login.create}
            </button>
          </>
        ) : (
          ui.login.closed
        )}
      </p>
    </div>
  )
}
