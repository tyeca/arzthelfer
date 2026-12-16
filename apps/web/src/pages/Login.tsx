import { useState, type FormEvent } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useApi } from '../api/context'
import { DEMO_EMAIL, DEMO_PASSWORD } from '../api/demo'
import { errorMessage, isUnauthorized } from '../api/errors'
import { useAuth } from '../auth/useAuth'

export function Login() {
  const api = useApi()
  const { state, login } = useAuth()
  const location = useLocation()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  if (state.status === 'authenticated') {
    const from = (location.state as { from?: string } | null)?.from
    return <Navigate to={from && from.startsWith('/') && !from.startsWith('//') ? from : '/'} replace />
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await login(email, password)
    } catch (err) {
      setError(err)
      setPassword('')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="login-page">
      <form className="login-card" onSubmit={onSubmit} aria-labelledby="login-title">
        <div className="brand">
          <span className="brand-name">Arzthelfer AI</span>
          <span className="brand-tagline">Telefonassistent für Arztpraxen</span>
        </div>
        <h1 id="login-title">Anmelden</h1>
        {state.status === 'anonymous' && state.expired && <p className="notice">Ihre Sitzung ist abgelaufen. Bitte melden Sie sich erneut an.</p>}
        <label>
          E-Mail
          <input type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
        </label>
        <label>
          Passwort
          <input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        </label>
        {error != null && (
          <p className="form-error" role="alert">
            {isUnauthorized(error) ? 'E-Mail oder Passwort ist falsch.' : errorMessage(error)}
          </p>
        )}
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Anmelden …' : 'Anmelden'}
        </button>
        {api.mode === 'demo' && (
          <div className="demo-hint">
            <strong>Demo-Zugang</strong> (nur erfundene Daten):
            <br />
            {DEMO_EMAIL} / {DEMO_PASSWORD}
            <br />
            <button
              type="button"
              className="link-button"
              onClick={() => {
                setEmail(DEMO_EMAIL)
                setPassword(DEMO_PASSWORD)
              }}
            >
              Zugangsdaten einsetzen
            </button>
          </div>
        )}
      </form>
    </div>
  )
}
