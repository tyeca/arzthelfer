import { useState } from 'react'
import { Link } from 'react-router'
import { useApi } from '../api/context'
import { staffReasonLabel } from '../api/labels'
import { CallTable } from '../components/CallTable'
import { FormError, LoadState, PageHeader } from '../components/ui'
import { relativeDateTime } from '../lib/format'
import { useLoad } from '../lib/useLoad'

export function Dashboard() {
  const api = useApi()
  const { data, error, loading, reload } = useLoad(() => api.dashboard(), [api], 5000)
  const [resolveError, setResolveError] = useState<unknown>(null)

  async function resolve(id: string) {
    setResolveError(null)
    try {
      await api.resolveTask(id)
      reload()
    } catch (e) {
      setResolveError(e)
    }
  }

  const tiles = data
    ? [
        { label: 'Anrufe heute', value: data.calls_today, to: '/anrufe' },
        { label: 'Geplant', value: data.scheduled, to: '/aufgaben?filter=geplant' },
        { label: 'Erfolgreich heute', value: data.completed, to: '/anrufe' },
        { label: 'Nicht erreicht heute', value: data.failed, to: '/anrufe' },
        { label: 'Für das Team', value: data.needs_staff, to: '/aufgaben?filter=team', highlight: data.needs_staff > 0 },
      ]
    : []

  return (
    <section>
      <PageHeader
        title="Dashboard"
        lead="Überblick über die Anrufe Ihrer Praxis."
        actions={
          <Link className="button primary" to="/aufgaben?neu=1">
            Anruf planen
          </Link>
        }
      />
      <LoadState loading={loading} error={error} onRetry={reload} />
      {data && (
        <>
          <div className="tiles">
            {tiles.map((t) => (
              <Link className={`tile${t.highlight ? ' tile-highlight' : ''}`} key={t.label} to={t.to}>
                <span className="tile-value">{t.value}</span>
                <span className="tile-label">{t.label}</span>
              </Link>
            ))}
          </div>

          <h2>Fälle für das Team</h2>
          <FormError error={resolveError} />
          {data.staff_queue.length === 0 ? (
            <p className="state">Keine offenen Fälle. Der Assistent hat alles erledigt.</p>
          ) : (
            <ul className="cards">
              {data.staff_queue.map((t) => (
                <li className="card" key={t.id}>
                  <div className="card-main">
                    <strong>{t.patient.full_name}</strong>
                    <span className="badge badge-warn">{staffReasonLabel(t.staff_reason)}</span>
                    <p>{t.summary ?? 'Keine Kurzfassung.'}</p>
                    {t.callback_wish && (
                      <p className="muted">
                        Rückrufwunsch: <strong>{t.callback_wish}</strong>
                      </p>
                    )}
                    <p className="muted">
                      {t.scenario.name}
                      {t.appointment_at && <> · Termin {relativeDateTime(t.appointment_at)}</>}
                    </p>
                  </div>
                  <div className="card-actions">
                    {t.last_call_id && (
                      <Link className="button" to={`/anrufe/${encodeURIComponent(t.last_call_id)}`}>
                        Gespräch ansehen
                      </Link>
                    )}
                    <button type="button" className="button" onClick={() => void resolve(t.id)}>
                      Erledigt
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}

          <h2>Letzte Anrufe</h2>
          {data.recent_calls.length === 0 ? <p className="state">Noch keine Anrufe.</p> : <CallTable calls={data.recent_calls} caption="Letzte Anrufe" />}
        </>
      )}
    </section>
  )
}
