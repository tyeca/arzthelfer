import type { ReactNode } from 'react'
import { errorMessage } from '../api/errors'
import type { Tone } from '../api/labels'

export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <span className={`badge badge-${tone}`}>{children}</span>
}

export function PageHeader({ title, lead, actions }: { title: string; lead?: string; actions?: ReactNode }) {
  return (
    <header className="page-header">
      <div>
        <h1>{title}</h1>
        {lead && <p className="lead">{lead}</p>}
      </div>
      {actions && <div className="page-actions">{actions}</div>}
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
