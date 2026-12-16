import { Link, useParams } from 'react-router'
import { useApi } from '../api/context'
import { callStatusLabels, outcomeLabel, scenarioKindLabels } from '../api/labels'
import { Badge, LoadState, PageHeader } from '../components/ui'
import { dateTime, duration, time } from '../lib/format'
import { useLoad } from '../lib/useLoad'

export function CallDetailPage() {
  const api = useApi()
  const { id = '' } = useParams()
  const { data: call, error, loading, reload } = useLoad(() => api.getCall(id), [api, id], 3000)
  const running = call && (call.status === 'dialing' || call.status === 'ringing' || call.status === 'in_progress')
  const o = call ? (running ? callStatusLabels[call.status] : outcomeLabel(call.outcome)) : null

  return (
    <section>
      <p className="breadcrumb">
        <Link to="/anrufe">← Alle Anrufe</Link>
      </p>
      <LoadState loading={loading} error={error} onRetry={reload} />
      {call && o && (
        <>
          <PageHeader title={`Anruf bei ${call.patient.full_name}`} lead={`${call.scenario.name} · ${scenarioKindLabels[call.scenario.kind] ?? call.scenario.kind} · Versuch ${call.attempt_no}`} />
          <div className="detail-grid">
            <div className="panel">
              <h2>Ergebnis</h2>
              <dl className="facts">
                <dt>Ergebnis</dt>
                <dd>
                  <Badge tone={o.tone}>{o.label}</Badge>
                </dd>
                <dt>Identität bestätigt</dt>
                <dd>{call.patient_verified ? 'Ja' : 'Nein'}</dd>
                <dt>Rückrufwunsch</dt>
                <dd>{call.callback_wish ?? '–'}</dd>
                <dt>Beginn</dt>
                <dd>{dateTime(call.started_at)}</dd>
                <dt>Dauer</dt>
                <dd>{duration(call.duration_seconds)}</dd>
              </dl>
              <h3>Kurzfassung für das Team</h3>
              <p>{call.summary ?? (running ? 'Das Gespräch läuft noch …' : 'Keine Kurzfassung.')}</p>
            </div>
            <div className="panel">
              <h2>Gesprächsverlauf</h2>
              {call.transcript.length === 0 ? (
                <p className="muted">{running ? 'Das Gespräch läuft. Der Verlauf erscheint nach dem Ende.' : 'Kein Gespräch zustande gekommen.'}</p>
              ) : (
                <ol className="transcript" aria-label="Gesprächsverlauf">
                  {call.transcript.map((l, i) => (
                    <li key={i} className={`bubble bubble-${l.role}`}>
                      <span className="bubble-meta">
                        {l.role === 'assistant' ? 'KI-Assistent' : 'Gesprächspartner'} · {time(l.at)}
                      </span>
                      {l.text}
                    </li>
                  ))}
                </ol>
              )}
              <p className="muted small">Es wird keine Tonaufnahme gespeichert, nur dieser Textverlauf.</p>
            </div>
          </div>
        </>
      )}
    </section>
  )
}
