import { useState, type FormEvent } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { CircleAlert, Eye, EyeOff } from 'lucide-react'
import { ApiError, post } from '../api/client'
import { dropUserData, useAuthConfig } from '../api/queries'
import { fieldText, formErrorText, it } from '../i18n/it'
import '../styles/login.css'

type Mode = 'login' | 'register' | 'reset'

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
      <button type="button" className="icon-btn" aria-label={shown ? it.login.hide : it.login.show} onClick={() => setShown(!shown)}>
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
  const [code, setCode] = useState('')
  const [error, setError] = useState<ApiError | null>(null)
  const [busy, setBusy] = useState(false)
  if (!config) return null

  const first = config.registration === 'first_user'
  const registering = first || mode === 'register'
  // Frame 27: a one-time code from the administrator to choose a new
  // password, which also signs in.
  const resetting = !first && mode === 'reset'
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      if (registering) await post('/auth/register', { username: username.trim(), password, email: email.trim() || undefined })
      else if (resetting) await post('/auth/reset', { username: username.trim(), code: code.trim(), new_password: password })
      else await post('/auth/login', { username: username.trim(), password })
      // Nothing of a previous session may show, not even for a moment.
      dropUserData(qc)
      await qc.invalidateQueries({ queryKey: ['me'] })
    } catch (err) {
      setError(err instanceof ApiError ? err : new ApiError(0, 'fallback', ''))
    } finally {
      setBusy(false)
    }
  }
  const fieldErr = (f: string) => {
    const c = error?.fieldCode(f) ?? (f === 'password' ? error?.fieldCode('new_password') : undefined)
    return c ? fieldText(c) : undefined
  }
  const message = error?.code === 'unauthorized' ? it.login.wrong : formErrorText(error, ['username', 'email', 'password', 'new_password'])
  const go = (m: Mode) => {
    setMode(m)
    setError(null)
  }

  return (
    <div className="login">
      <div className="login-brand">
        <img className="logo" src="/logo.png" alt="" />
        <b>{it.app}</b>
      </div>
      <form className="card login-card" onSubmit={submit} noValidate>
        <h1>{first ? it.login.firstTitle : registering ? it.login.registerTitle : resetting ? it.login.resetTitle : it.login.title}</h1>
        {first && <p className="muted">{it.login.firstHelp}</p>}
        {!first && registering && <p className="muted">{it.login.registerHelp}</p>}
        {resetting && <p className="muted">{it.login.resetHelp}</p>}
        <div className="field">
          <label htmlFor="l-user">{it.settings.username}</label>
          <input id="l-user" className="input" value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus />
          {fieldErr('username') && <span className="field-error">{fieldErr('username')}</span>}
        </div>
        {resetting && (
          <div className="field">
            <label htmlFor="l-code">{it.login.code}</label>
            <input id="l-code" className="input code-input" value={code} onChange={(e) => setCode(e.target.value)} autoComplete="one-time-code"
              autoCapitalize="characters" spellCheck={false} placeholder="XXXX-XXXX-XXXX" />
          </div>
        )}
        {registering && (
          <div className="field">
            <label htmlFor="l-email">{it.settings.email}</label>
            <input id="l-email" className="input" type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" />
            {fieldErr('email') && <span className="field-error">{fieldErr('email')}</span>}
          </div>
        )}
        <div className="field">
          <label htmlFor="l-pw">{resetting ? it.login.newPassword : it.settings.password}</label>
          <PasswordInput id="l-pw" value={password} onChange={setPassword} autoComplete={registering || resetting ? 'new-password' : 'current-password'}
            placeholder={registering && !first ? it.login.minLength : undefined} />
          {(first || resetting) && !fieldErr('password') && <span className="faint small">{it.login.minLength}.</span>}
          {fieldErr('password') && <span className="field-error">{fieldErr('password')}</span>}
        </div>
        {message && (
          <div className="form-error with-icon">
            <CircleAlert />
            {message}
          </div>
        )}
        <button type="submit" className="btn dark wide" disabled={busy}>
          {registering ? it.login.create : resetting ? it.login.resetSubmit : it.login.submit}
        </button>
        {first && <div className="note-box">{it.login.firstNote}</div>}
        {!first && mode === 'login' && (
          <button type="button" className="link-btn center" onClick={() => go('reset')}>
            {it.login.haveCode}
          </button>
        )}
      </form>
      <p className="login-foot muted">
        {first ? null : resetting ? (
          <>
            {it.login.remember}{' '}
            <button type="button" className="link-btn" onClick={() => go('login')}>
              {it.login.submit}
            </button>
          </>
        ) : registering ? (
          <>
            {it.login.haveAccount}{' '}
            <button type="button" className="link-btn" onClick={() => go('login')}>
              {it.login.submit}
            </button>
          </>
        ) : config.registration === 'open' ? (
          <>
            {it.login.noAccount}{' '}
            <button type="button" className="link-btn" onClick={() => go('register')}>
              {it.login.create}
            </button>
          </>
        ) : (
          it.login.closed
        )}
      </p>
    </div>
  )
}
