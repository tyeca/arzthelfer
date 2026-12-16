import { useState } from 'react'
import { useApi } from '../api/context'
import { outcomeLabel, scenarioKindLabels } from '../api/labels'
import type { Scenario } from '../api/types'
import { useMe } from '../auth/useAuth'
import { Badge, FormError, LoadState, PageHeader } from '../components/ui'
import { useLoad } from '../lib/useLoad'

export function Scenarios() {
  const api = useApi()
  const me = useMe()
  const canEdit = me.user.role === 'practice_admin'
  const { data, error, loading, reload } = useLoad(() => api.listScenarios(), [api])
  const [actionError, setActionError] = useState<unknown>(null)

  async function toggle(s: Scenario) {
    setActionError(null)
    try {
      await api.setScenarioActive(s.id, !s.active)
      reload()
    } catch (e) {
      setActionError(e)
    }
  }

  return (
    <section>
      <PageHeader title="Szenarien" lead="Was der Assistent im Gespräch tut: Ziel, Begrüßung, Fragen und wann er an das Team übergibt." />
      <p className="notice">
        Der Assistent stellt sich immer als KI vor, nennt Details erst nach Bestätigung der Identität, gibt keine medizinischen Auskünfte und ändert keine Termine selbst.
      </p>
      <FormError error={actionError} />
      <LoadState loading={loading} error={error} empty={data?.items.length === 0} emptyText="Keine Szenarien." onRetry={reload} />
      <div className="scenario-list">
        {data?.items.map((s) => (
          <article className="panel scenario" key={s.id} aria-labelledby={`sc-${s.id}`}>
            <header className="scenario-head">
              <div>
                <h2 id={`sc-${s.id}`}>{s.name}</h2>
                <span className="muted">
                  {scenarioKindLabels[s.kind] ?? s.kind} · Version {s.version}
                </span>
              </div>
              <div className="scenario-state">
                <Badge tone={s.active ? 'ok' : 'neutral'}>{s.active ? 'Aktiv' : 'Inaktiv'}</Badge>
                {canEdit && (
                  <button type="button" className="button" onClick={() => void toggle(s)}>
                    {s.active ? 'Deaktivieren' : 'Aktivieren'}
                  </button>
                )}
              </div>
            </header>
            <dl className="facts">
              <dt>Ziel</dt>
              <dd>{s.definition.goal}</dd>
              <dt>Begrüßung</dt>
              <dd>„{s.definition.greeting}“</dd>
              {s.definition.questions.length > 0 && (
                <>
                  <dt>Fragen</dt>
                  <dd>
                    <ul>
                      {s.definition.questions.map((q) => (
                        <li key={q}>{q}</li>
                      ))}
                    </ul>
                  </dd>
                </>
              )}
              <dt>Übergabe an das Team</dt>
              <dd>{s.definition.handoff}</dd>
              {s.definition.settings?.retry_minutes && s.definition.settings.retry_minutes.length > 0 && (
                <>
                  <dt>Wiederholung</dt>
                  <dd>
                    {s.definition.settings.retry_minutes.map((m) => (m >= 60 && m % 60 === 0 ? `${m / 60} h` : `${m} min`)).join(', ')} nach Nichterreichen
                  </dd>
                </>
              )}
              <dt>Mögliche Ergebnisse</dt>
              <dd className="badges">
                {s.definition.allowed_outcomes.map((o) => {
                  const l = outcomeLabel(o)
                  return (
                    <Badge key={o} tone={l.tone}>
                      {l.label}
                    </Badge>
                  )
                })}
              </dd>
            </dl>
          </article>
        ))}
      </div>
    </section>
  )
}
