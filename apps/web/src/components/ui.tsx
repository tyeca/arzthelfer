import { Bell, Search } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router'
import { errorMessage } from '../api/errors'
import type { Tone } from '../api/labels'
import { useMe } from '../auth/useAuth'
import { initials, useShell } from '../lib/shell'

export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <span className={`badge badge-${tone}`}>{children}</span>
}

export function Avatar({ name, small, bot }: { name: string; small?: boolean; bot?: boolean }) {
  return (
    <span className={`avatar${small ? ' avatar-sm' : ''}${bot ? ' avatar-bot' : ''}`} aria-hidden="true">
      {bot ? 'KI' : initials(name)}
    </span>
  )
}

// The top bar of every page: title, patient search, team inbox and the user.
export function PageHeader({ title, lead, actions }: { title: string; lead?: string; actions?: ReactNode }) {
  const me = useMe()
  const { needsStaff } = useShell()
  const navigate = useNavigate()
  const [q, setQ] = useState('')
  return (
    <header className="card topbar">
      <div className="topbar-title">
        <h1>{title}</h1>
        {lead && <p>{lead}</p>}
      </div>
      {actions && <div className="page-actions">{actions}</div>}
      <div className="topbar-tools">
        <form
          className="search"
          role="search"
          onSubmit={(e) => {
            e.preventDefault()
            navigate(`/patienten?q=${encodeURIComponent(q.trim())}`)
          }}
        >
          <Search size={16} />
          <input type="search" aria-label="Patienten suchen" placeholder="Patienten suchen …" value={q} onChange={(e) => setQ(e.target.value)} />
        </form>
        <Link className="icon-button" to="/aufgaben?filter=team" aria-label={needsStaff > 0 ? `${needsStaff} Fälle für das Team` : 'Keine offenen Fälle'} title="Fälle für das Team">
          <Bell size={18} />
          {needsStaff > 0 && <span className="dot" />}
        </Link>
        <div className="user-chip">
          <Avatar name={me.user.display_name} />
          <div className="user-chip-text">
            <strong>{me.user.display_name}</strong>
            <span>{me.user.role === 'practice_admin' ? 'Praxisleitung' : 'Praxisteam'}</span>
          </div>
        </div>
      </div>
    </header>
  )
}

// Loading / error / empty states for a loaded list or record.
export function LoadState({ loading, error, empty, emptyText, onRetry }: { loading: boolean; error: unknown; empty?: boolean; emptyText?: string; onRetry?: () => void }) {
  if (loading) return <p className="state" role="status">Wird geladen …</p>
  if (error)
    return (
      <div className="state state-error" role="alert">
        {errorMessage(error)}{' '}
        {onRetry && (
          <button type="button" className="link-button" onClick={onRetry}>
            Erneut versuchen
          </button>
        )}
      </div>
    )
  if (empty) return <p className="state">{emptyText ?? 'Keine Einträge.'}</p>
  return null
}

export function FormError({ error }: { error: unknown }) {
  if (!error) return null
  return (
    <p className="form-error" role="alert">
      {errorMessage(error)}
    </p>
  )
}
