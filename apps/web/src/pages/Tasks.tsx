import { PhoneCall } from 'lucide-react'
import { useMemo, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useApi } from '../api/context'
import { outcomeLabel, staffReasonLabel, taskStatusLabels } from '../api/labels'
import type { Patient, Scenario, Task, TaskFilter } from '../api/types'
import { useMe } from '../auth/useAuth'
import { Avatar, Badge, FormError, LoadState, PageHeader } from '../components/ui'
import { fromLocalInput, relativeDateTime, toLocalInput } from '../lib/format'
import { useLoad } from '../lib/useLoad'

const filters: { key: string; label: string; filter: TaskFilter }[] = [
  { key: 'alle', label: 'Alle', filter: {} },
  { key: 'geplant', label: 'Geplant', filter: { status: 'pending' } },
  { key: 'team', label: 'Für das Team', filter: { needs_staff: true } },
  { key: 'abgeschlossen', label: 'Abgeschlossen', filter: { status: 'completed' } },
]

export function Tasks() {
  const api = useApi()
  const [params, setParams] = useSearchParams()
  const filterKey = params.get('filter') ?? 'alle'
  const current = filters.find((f) => f.key === filterKey) ?? filters[0]
  const showForm = params.has('neu')
  const { data, error, loading, reload } = useLoad(() => api.listTasks(current.filter), [api, current.key], 3000)
  const [actionError, setActionError] = useState<unknown>(null)

  function setParam(key: string, value: string | null) {
    const next = new URLSearchParams(params)
    if (value === null) next.delete(key)
    else next.set(key, value)
    setParams(next, { replace: true })
  }

  async function act(fn: () => Promise<unknown>) {
    setActionError(null)
    try {
      await fn()
      reload()
    } catch (e) {
      setActionError(e)
    }
  }

  return (
    <div className="stack">
      <PageHeader
        title="Aufgaben"
        lead="Jede Aufgabe ist ein Anrufauftrag an den Assistenten, mit automatischen Wiederholungen."
        actions={
          !showForm && (
            <button type="button" className="button primary" onClick={() => setParam('neu', '1')}>
              <PhoneCall size={16} aria-hidden="true" /> Anruf planen
            </button>
          )
        }
      />
      {showForm && (
        <NewTaskForm
          preselectPatient={params.get('patient') ?? undefined}
          onClose={() => {
            const next = new URLSearchParams(params)
            next.delete('neu')
            next.delete('patient')
            setParams(next, { replace: true })
          }}
          onCreated={reload}
        />
      )}
      <div className="tabs" role="tablist" aria-label="Filter">
        {filters.map((f) => (
          <button key={f.key} type="button" role="tab" aria-selected={f.key === current.key} className={f.key === current.key ? 'tab active' : 'tab'} onClick={() => setParam('filter', f.key === 'alle' ? null : f.key)}>
            {f.label}
          </button>
        ))}
      </div>
      <FormError error={actionError} />
      <LoadState loading={loading} error={error} empty={data?.items.length === 0} emptyText="Keine Aufgaben in dieser Ansicht." onRetry={reload} />
      {data && data.items.length > 0 && (
        <div className="card table-card">
          <table>
            <caption className="sr-only">Aufgaben</caption>
            <thead>
              <tr>
                <th scope="col">Anruf</th>
                <th scope="col">Person</th>
                <th scope="col">Szenario</th>
                <th scope="col">Termin</th>
                <th scope="col">Status</th>
                <th scope="col">Versuche</th>
                <th scope="col">
                  <span className="sr-only">Aktionen</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((t) => (
                <TaskRow key={t.id} task={t} onCancel={() => act(() => api.cancelTask(t.id))} onResolve={() => act(() => api.resolveTask(t.id))} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function TaskRow({ task: t, onCancel, onResolve }: { task: Task; onCancel: () => void; onResolve: () => void }) {
  const st = taskStatusLabels[t.status] ?? { label: t.status, tone: 'neutral' as const }
  const o = outcomeLabel(t.outcome)
  return (
    <tr>
      <td className="nowrap">{relativeDateTime(t.status === 'pending' && t.next_attempt_at ? t.next_attempt_at : t.scheduled_at)}</td>
      <td>
        <span className="person">
          <Avatar name={t.patient.full_name} small />
          {t.patient.full_name}
        </span>
      </td>
      <td>{t.scenario.name}</td>
      <td className="nowrap">{t.appointment_at ? relativeDateTime(t.appointment_at) : '–'}</td>
      <td>
        <Badge tone={st.tone}>{t.status === 'in_progress' ? <span className="pulse">{st.label}</span> : st.label}</Badge>
        {t.outcome && t.status !== 'in_progress' && (
          <>
            {' '}
            <Badge tone={o.tone}>{o.label}</Badge>
          </>
        )}
        {t.needs_staff && (
          <>
            {' '}
            <Badge tone="warn">Team: {staffReasonLabel(t.staff_reason)}</Badge>
          </>
        )}
      </td>
      <td className="nowrap">
        {t.attempts} / {t.max_attempts}
      </td>
      <td className="row-actions">
        {t.last_call_id && <Link to={`/anrufe/${encodeURIComponent(t.last_call_id)}`}>Gespräch</Link>}
        {(t.status === 'pending' || t.status === 'queued') && (
          <button type="button" className="link-button danger" onClick={onCancel}>
            Abbrechen
          </button>
        )}
        {t.needs_staff && (
          <button type="button" className="link-button" onClick={onResolve}>
            Erledigt
          </button>
        )}
      </td>
    </tr>
  )
}

function NewTaskForm({ preselectPatient, onClose, onCreated }: { preselectPatient?: string; onClose: () => void; onCreated: () => void }) {
  const api = useApi()
  const me = useMe()
  const patients = useLoad(() => api.listPatients(), [api])
  const scenarios = useLoad(() => api.listScenarios(), [api])
  const [patientId, setPatientId] = useState(preselectPatient ?? '')
  const [scenarioId, setScenarioId] = useState('')
  const [appointment, setAppointment] = useState(() => toLocalInput(nextDayAt(10)))
  const [when, setWhen] = useState<'now' | 'later'>('now')
  const [scheduled, setScheduled] = useState(() => toLocalInput(nextDayAt(9)))
  const [message, setMessage] = useState('')
  const [maxAttempts, setMaxAttempts] = useState(3)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [created, setCreated] = useState<{ at: string; soon: boolean } | null>(null)
  // One key per form instance: a double click never creates two calls.
  const [idempotencyKey, setIdempotencyKey] = useState(newKey)

  const activeScenarios = useMemo(() => (scenarios.data?.items ?? []).filter((s: Scenario) => s.active), [scenarios.data])
  const scenario = activeScenarios.find((s) => s.id === scenarioId) ?? null
  const needsAppointment = scenario ? scenario.kind !== 'message' && scenario.kind !== 'callback' : false
  const callable = (patients.data?.items ?? []).filter((p: Patient) => p.call_consent === 'granted')
  const blocked = (patients.data?.items ?? []).filter((p: Patient) => p.call_consent !== 'granted')

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      const sched = when === 'now' ? new Date() : fromLocalInput(scheduled)
      const appt = needsAppointment ? fromLocalInput(appointment) : null
      const task = await api.createTask(
        {
          patient_id: patientId,
          scenario_id: scenarioId,
          appointment_at: appt ? appt.toISOString() : null,
          scheduled_at: (sched ?? new Date()).toISOString(),
          max_attempts: maxAttempts,
          message: scenario?.kind === 'message' ? message : undefined,
        },
        idempotencyKey,
      )
      // The api moves a call outside the practice's call times to the next allowed slot.
      const at = task.next_attempt_at ?? task.scheduled_at
      setCreated({ at, soon: new Date(at).getTime() - Date.now() < 2 * 60_000 })
      setIdempotencyKey(newKey())
      onCreated()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  if (created) {
    const { at, soon } = created
    return (
      <div className="card form-panel" role="status">
        <p>
          <strong>Aufgabe angelegt.</strong>{' '}
          {soon
            ? 'Der Assistent ruft gleich an. Das Ergebnis erscheint unten und auf dem Dashboard.'
            : `Der Anruf ist geplant für ${relativeDateTime(at)}${when === 'now' ? ' (nächste Anrufzeit der Praxis)' : ''}.`}
        </p>
        <div className="form-actions">
          <button type="button" className="button" onClick={() => setCreated(null)}>
            Weiteren Anruf planen
          </button>
          <button type="button" className="button" onClick={onClose}>
            Schließen
          </button>
        </div>
      </div>
    )
  }

  return (
    <form className="card form-panel" onSubmit={onSubmit} aria-label="Neuen Anruf planen">
      <h2>Neuen Anruf planen</h2>
      <LoadState loading={patients.loading || scenarios.loading} error={patients.error ?? scenarios.error} />
      <div className="form-grid">
        <div className="field">
          <label htmlFor="task-patient">Person</label>
          <select id="task-patient" required value={patientId} onChange={(e) => setPatientId(e.target.value)} aria-describedby={blocked.length > 0 ? 'task-patient-hint' : undefined}>
            <option value="">Bitte wählen …</option>
            {callable.map((p) => (
              <option key={p.id} value={p.id}>
                {p.full_name}
              </option>
            ))}
          </select>
          {blocked.length > 0 && (
            <span className="hint" id="task-patient-hint">
              Ohne Einwilligung nicht wählbar: {blocked.map((p) => p.full_name).join(', ')}
            </span>
          )}
        </div>
        <label>
          Szenario
          <select required value={scenarioId} onChange={(e) => setScenarioId(e.target.value)}>
            <option value="">Bitte wählen …</option>
            {activeScenarios.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
        {needsAppointment && (
          <label>
            Termin der Person
            <input type="datetime-local" required value={appointment} onChange={(e) => setAppointment(e.target.value)} />
          </label>
        )}
        {scenario?.kind === 'message' && (
          <label className="span-2">
            Nachricht (keine Befunde oder Diagnosen)
            <textarea required maxLength={500} rows={3} value={message} onChange={(e) => setMessage(e.target.value)} placeholder="z. B. Ihr Rezept liegt ab morgen zur Abholung bereit." />
          </label>
        )}
        <fieldset className="span-2">
          <legend>Wann anrufen?</legend>
          <label className="inline">
            <input type="radio" name="when" checked={when === 'now'} onChange={() => setWhen('now')} /> Sofort
          </label>
          <label className="inline">
            <input type="radio" name="when" checked={when === 'later'} onChange={() => setWhen('later')} /> Zu einem Zeitpunkt
          </label>
          <span className="hint span-2">
            Anrufzeiten der Praxis: {me.tenant.call_window_start}–{me.tenant.call_window_end} Uhr, außer sonn- und feiertags. Außerhalb davon ruft der Assistent zur nächsten Anrufzeit an.
          </span>
          {when === 'later' && <input type="datetime-local" aria-label="Zeitpunkt des Anrufs" required value={scheduled} onChange={(e) => setScheduled(e.target.value)} />}
        </fieldset>
        <label>
          Versuche bei Nichterreichen
          <select value={maxAttempts} onChange={(e) => setMaxAttempts(Number(e.target.value))}>
            {[1, 2, 3, 4, 5].map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
      </div>
      <FormError error={error} />
      <div className="form-actions">
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Wird angelegt …' : 'Anruf planen'}
        </button>
        <button type="button" className="button" onClick={onClose}>
          Abbrechen
        </button>
      </div>
    </form>
  )
}

function nextDayAt(hour: number): Date {
  const d = new Date(Date.now() + 86400_000)
  d.setHours(hour, 0, 0, 0)
  return d
}

function newKey(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID() : `${Date.now()}-${Math.random()}`
}
