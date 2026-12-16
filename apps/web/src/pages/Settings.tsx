import { useState } from 'react'
import { useApi } from '../api/context'
import { DemoApi } from '../api/demo'
import { useMe } from '../auth/useAuth'
import { PageHeader } from '../components/ui'

export function Settings() {
  const api = useApi()
  const me = useMe()
  const [resetDone, setResetDone] = useState(false)
  return (
    <div className="stack">
      <PageHeader title="Einstellungen" lead="Praxisdaten und Anrufzeiten." />
      <div className="card">
        <h2>Praxis</h2>
        <dl className="facts">
          <dt>Name</dt>
          <dd>{me.tenant.name}</dd>
          <dt>Zeitzone</dt>
          <dd>{me.tenant.timezone}</dd>
          <dt>Anrufzeiten</dt>
          <dd>
            {me.tenant.call_window_start} – {me.tenant.call_window_end} Uhr
          </dd>
        </dl>
        <p className="muted small">Änderungen an Praxisdaten und Teammitgliedern nimmt derzeit der Arzthelfer-AI-Support vor.</p>
      </div>
      <div className="card">
        <h2>Ihr Konto</h2>
        <dl className="facts">
          <dt>Name</dt>
          <dd>{me.user.display_name}</dd>
          <dt>E-Mail</dt>
          <dd>{me.user.email}</dd>
          <dt>Rolle</dt>
          <dd>{me.user.role === 'practice_admin' ? 'Praxisleitung' : 'Praxisteam'}</dd>
        </dl>
      </div>
      {api instanceof DemoApi && (
        <div className="card">
          <h2>Demo</h2>
          <p>Setzt alle erfundenen Daten auf den Ausgangszustand zurück.</p>
          <button
            type="button"
            className="button"
            onClick={() => {
              api.reset()
              setResetDone(true)
            }}
          >
            Demo-Daten zurücksetzen
          </button>
          {resetDone && <p role="status">Zurückgesetzt.</p>}
        </div>
      )}
    </div>
  )
}
