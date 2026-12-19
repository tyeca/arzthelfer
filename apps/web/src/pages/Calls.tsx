import { ArrowLeftRight, Calendar, CheckCircle2, Clock, FileText, Flag, Headphones, PhoneCall, Repeat, ShieldCheck, Sparkles, Workflow } from 'lucide-react'
import { useEffect, useMemo } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { useApi } from '../api/context'
import { outcomeLabels, scenarioKindLabels } from '../api/labels'
import type { CallDetail } from '../api/types'
import { Avatar, Badge, LoadState, PageHeader } from '../components/ui'
import { callLook, isRunning } from '../lib/callVisual'
import { dateTime, duration, relativeDateTime, time, timeShort } from '../lib/format'
import { useLoad } from '../lib/useLoad'

// Calls workspace: list on the left, conversation in the middle, AI analysis
// on the right. /anrufe opens the newest call, /anrufe/:id a given one.
export function Calls() {
  const api = useApi()
  const { id } = useParams()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const outcome = params.get('ergebnis') ?? ''
  const list = useLoad(() => api.listCalls({ outcome: outcome || undefined, limit: 200 }), [api, outcome], 5000)
  const items = useMemo(() => list.data?.items ?? [], [list.data])

  useEffect(() => {
    if (!id && items.length > 0 && window.matchMedia?.('(min-width: 901px)').matches !== false) {
      navigate(`/anrufe/${encodeURIComponent(items[0].id)}${params.toString() ? `?${params}` : ''}`, { replace: true })
    }
  }, [id, items, navigate, params])

  return (
    <>
      <PageHeader title="Anrufe" lead="Jedes Gespräch des Assistenten mit Verlauf, Ergebnis und KI-Analyse." />
      <div className="calls">
        <section className="card call-list" aria-label="Anrufliste">
          <div className="call-list-head">
            <div className="row">
              <h2>Anrufe</h2>
              <span className="chip">{items.length}</span>
            </div>
            <label className="sr-only" htmlFor="call-filter">
              Ergebnis
            </label>
            <select
              id="call-filter"
              value={outcome}
              onChange={(e) => {
                const next = new URLSearchParams(params)
                if (e.target.value) next.set('ergebnis', e.target.value)
                else next.delete('ergebnis')
                setParams(next, { replace: true })
              }}
            >
              <option value="">Alle Ergebnisse</option>
              {Object.entries(outcomeLabels).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
            </select>
          </div>
          <LoadState loading={list.loading} error={list.error} empty={items.length === 0} emptyText="Keine Anrufe gefunden." onRetry={list.reload} />
          <ul className="call-items">
            {items.map((c) => {
              const look = callLook(c)
              return (
                <li key={c.id} className="call-item">
                  <Link to={`/anrufe/${encodeURIComponent(c.id)}${params.toString() ? `?${params}` : ''}`} className={c.id === id ? 'active' : undefined} aria-current={c.id === id ? 'page' : undefined}>
                    <span className={`call-icon tone-${look.tone}`} aria-hidden="true">
                      <look.Icon size={16} />
                    </span>
                    <span className="call-item-main">
                      <strong translate="no">{c.patient.full_name}</strong>
                      <span className="call-item-sub">
                        {c.scenario.name} · {isRunning(c) ? <span className="pulse">{look.label}</span> : look.label}
                      </span>
                      <span className="call-item-meta">
                        <span className="chip">
                          <Calendar size={11} aria-hidden="true" /> {relativeDateTime(c.started_at)}
                        </span>
                        {(c.duration_seconds ?? 0) > 0 && (
                          <span className="chip">
                            <Clock size={11} aria-hidden="true" /> {duration(c.duration_seconds)}
                          </span>
                        )}
                      </span>
                    </span>
                  </Link>
                </li>
              )
            })}
          </ul>
        </section>
        {id ? <CallView id={id} /> : <p className="state">Wählen Sie links einen Anruf.</p>}
      </div>
    </>
  )
}

function CallView({ id }: { id: string }) {
  const api = useApi()
  const { data: call, error, loading, reload } = useLoad(() => api.getCall(id), [api, id], 3000)
  if (!call) return <LoadState loading={loading} error={error} onRetry={reload} />
  return (
    <>
      <Conversation call={call} />
      <Analysis call={call} />
    </>
  )
}

function Conversation({ call }: { call: CallDetail }) {
  const running = isRunning(call)
  const lines = call.transcript
  const start = new Date(call.answered_at ?? call.started_at).getTime()
  const end = call.ended_at ? new Date(call.ended_at).getTime() : lines.length ? new Date(lines[lines.length - 1].at).getTime() + 3000 : start
  const total = Math.max(1, end - start)
  const segs = lines.map((l, i) => {
    const from = new Date(l.at).getTime()
    const to = i + 1 < lines.length ? new Date(lines[i + 1].at).getTime() : end
    return { role: l.role, share: Math.max(0.01, (to - from) / total) }
  })
  const sum = segs.reduce((a, s) => a + s.share, 0) || 1

  return (
    <section className="card call-center" aria-label="Gespräch">
      <div className="timeline">
        <span className="timeline-badge" aria-hidden="true">
          <PhoneCall size={18} />
        </span>
        {segs.length > 0 ? (
          <div className="timeline-track" role="img" aria-label="Gesprächsablauf: wer wann gesprochen hat">
            {segs.map((s, i) => (
              <span key={i} className={`timeline-seg ${s.role}`} style={{ flexGrow: s.share / sum, flexBasis: 0 }} />
            ))}
          </div>
        ) : (
          <div className="timeline-track muted small">{running ? 'Gespräch läuft …' : 'Kein Gespräch zustande gekommen'}</div>
        )}
        <span className="timeline-time">{duration(call.duration_seconds)}</span>
      </div>
      <div className="legend">
        <span>
          <i className="lg-assistant" />
          KI-Assistent
        </span>
        <span>
          <i className="lg-patient" />
          <span translate="no">{call.patient.full_name}</span>
        </span>
        <span>Keine Tonaufnahme gespeichert, nur der Textverlauf (DSGVO).</span>
      </div>
      <div className="call-center-head">
        <h2>Gesprächsverlauf</h2>
      </div>
      {lines.length === 0 ? (
        <p className="muted chat-empty">
          {running ? 'Das Gespräch läuft. Der Verlauf erscheint nach dem Ende.' : 'Niemand hat abgenommen, daher gibt es keinen Verlauf.'}
        </p>
      ) : (
        // translate="no": the transcript is already in the call's language.
        // A browser translating the (German) page would garble it into
        // repeated syllables ("будетдетдедома") and translate names.
        <ol className="chat" aria-label="Gesprächsverlauf" translate="no">
          {lines.map((l, i) => (
            <li key={i} className={`msg ${l.role}`}>
              {l.role === 'assistant' ? <Avatar name="KI" bot small /> : <Avatar name={call.patient.full_name} small />}
              <div className="msg-body">
                <span className="msg-name">
                  {l.role === 'assistant' ? 'KI-Assistent' : call.patient.full_name}
                  <span>{time(l.at)}</span>
                </span>
                <span className="bubble">{l.text}</span>
              </div>
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}

function Analysis({ call }: { call: CallDetail }) {
  const look = callLook(call)
  const running = isRunning(call)
  return (
    <aside className="call-side" aria-label="Analyse">
      <section className="card">
        <div className="parties">
          <div className="party">
            <Avatar name="KI" bot small />
            <span className="party-text">
              <strong>KI-Assistent</strong>
              <span>Anrufer</span>
            </span>
          </div>
          <ArrowLeftRight size={18} className="parties-arrow" aria-hidden="true" />
          <div className="party right">
            <Avatar name={call.patient.full_name} small />
            <span className="party-text">
              <strong translate="no">{call.patient.full_name}</strong>
              <span>Angerufen</span>
            </span>
          </div>
        </div>
        <div className="call-facts">
          <span>{dateTime(call.started_at)}</span>
          <span className="chip">{duration(call.duration_seconds)}</span>
          <Badge tone={look.tone}>{running ? <span className="pulse">{look.label}</span> : look.label}</Badge>
        </div>
      </section>
      <section className="card">
        <div className="ai-head">
          <Sparkles size={16} aria-hidden="true" /> KI-Analyse
        </div>
        <div className="ai-summary-title">
          <FileText size={16} aria-hidden="true" /> Kurzfassung für das Team
        </div>
        <p className="ai-summary">{call.summary ?? (running ? 'Das Gespräch läuft noch …' : 'Keine Kurzfassung.')}</p>
        <ul className="ai-rows">
          <li>
            <Flag size={16} aria-hidden="true" />
            <span>Ergebnis</span>
            <Badge tone={look.tone}>{look.label}</Badge>
          </li>
          <li>
            <ShieldCheck size={16} aria-hidden="true" />
            <span>Identität bestätigt</span>
            <Badge tone={call.patient_verified ? 'ok' : 'neutral'}>{call.patient_verified ? 'Ja' : 'Nein'}</Badge>
          </li>
          <li>
            <Headphones size={16} aria-hidden="true" />
            <span>Rückrufwunsch</span>
            <span className="ai-value">{call.callback_wish ?? '–'}</span>
          </li>
          <li>
            <Workflow size={16} aria-hidden="true" />
            <span>Szenario</span>
            <span className="ai-value">{scenarioKindLabels[call.scenario.kind] ?? call.scenario.name}</span>
          </li>
          <li>
            <Repeat size={16} aria-hidden="true" />
            <span>Versuch</span>
            <span className="ai-value">{call.attempt_no}</span>
          </li>
          <li>
            <CheckCircle2 size={16} aria-hidden="true" />
            <span>Beginn · Ende</span>
            <span className="ai-value">
              {timeShort(call.started_at)} – {call.ended_at ? timeShort(call.ended_at) : '…'}
            </span>
          </li>
        </ul>
      </section>
    </aside>
  )
}
