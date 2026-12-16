import { CalendarClock, CheckCircle2, Headphones, PhoneCall, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useApi } from '../api/context'
import { outcomeLabel, staffReasonLabel } from '../api/labels'
import type { CallSummary, Dashboard as DashboardData, Task } from '../api/types'
import { useMe } from '../auth/useAuth'
import { AreaChart } from '../components/AreaChart'
import { MiniCalendar } from '../components/MiniCalendar'
import { FormError, LoadState, PageHeader } from '../components/ui'
import { callLook, isRunning } from '../lib/callVisual'
import { addDays, dayKey, relativeDateTime, shortDay, timeShort, weekdayOf } from '../lib/format'
import { useShell } from '../lib/shell'
import { useLoad } from '../lib/useLoad'

interface Data {
  dash: DashboardData
  calls: CallSummary[]
  planned: Task[]
}

export function Dashboard() {
  const api = useApi()
  const me = useMe()
  const shell = useShell()
  const { data, error, loading, reload } = useLoad(
    async (): Promise<Data> => {
      const [dash, calls, planned] = await Promise.all([api.dashboard(), api.listCalls({ limit: 200 }), api.listTasks({ status: 'pending' })])
      return { dash, calls: calls.items, planned: planned.items }
    },
    [api],
    5000,
  )
  const [today] = useState(() => dayKey(new Date()))
  const [selected, setSelected] = useState(today)
  const [resolveError, setResolveError] = useState<unknown>(null)

  async function resolve(id: string) {
    setResolveError(null)
    try {
      await api.resolveTask(id)
      reload()
      shell.refresh()
    } catch (e) {
      setResolveError(e)
    }
  }

  const first = me.user.display_name.split(' ')[0]
  return (
    <>
      <PageHeader
        title="Dashboard"
        lead={`Willkommen, ${first}. Das hat Ihr KI-Assistent heute erledigt.`}
        actions={
          <Link className="button primary" to="/aufgaben?neu=1">
            <PhoneCall size={16} aria-hidden="true" /> Anruf planen
          </Link>
        }
      />
      <LoadState loading={loading} error={error} onRetry={reload} />
      {data && <DashboardBody data={data} today={today} selected={selected} onSelect={setSelected} onResolve={resolve} resolveError={resolveError} />}
    </>
  )
}

function DashboardBody({ data, today, selected, onSelect, onResolve, resolveError }: { data: Data; today: string; selected: string; onSelect: (k: string) => void; onResolve: (id: string) => void; resolveError: unknown }) {
  const { dash, calls, planned } = data
  const todayCalls = calls.filter((c) => dayKey(c.started_at) === today)
  const talkedMinutes = Math.round(todayCalls.reduce((s, c) => s + (c.duration_seconds ?? 0), 0) / 60)
  const reachedRate = dash.calls_today ? Math.round((dash.completed / dash.calls_today) * 100) : 0
  const nextPlanned = [...planned].sort((a, b) => (a.next_attempt_at ?? a.scheduled_at).localeCompare(b.next_attempt_at ?? b.scheduled_at))[0]

  const week = useMemo(() => {
    const days = Array.from({ length: 7 }, (_, i) => addDays(today, i - 6))
    const counts = new Map(days.map((d) => [d, 0]))
    for (const c of calls) {
      const k = dayKey(c.started_at)
      if (counts.has(k)) counts.set(k, (counts.get(k) ?? 0) + 1)
    }
    return days.map((d) => ({ label: weekdayOf(d), title: `${weekdayOf(d)}, ${shortDay(d)}`, value: counts.get(d) ?? 0 }))
  }, [calls, today])

  const outcomes = useMemo(() => {
    const since = addDays(today, -6)
    const counts = new Map<string, number>()
    for (const c of calls) {
      if (dayKey(c.started_at) < since || !c.outcome) continue
      counts.set(c.outcome, (counts.get(c.outcome) ?? 0) + 1)
    }
    return [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 6)
  }, [calls, today])
  const outMax = Math.max(1, ...outcomes.map((o) => o[1]))

  const plannedDays = new Set(planned.map((t) => dayKey(t.next_attempt_at ?? t.scheduled_at)))
  const dayTasks = planned
    .filter((t) => dayKey(t.next_attempt_at ?? t.scheduled_at) === selected)
    .sort((a, b) => (a.next_attempt_at ?? a.scheduled_at).localeCompare(b.next_attempt_at ?? b.scheduled_at))

  return (
    <div className="dash">
      <div className="dash-main">
        <div className="kpis">
          <Link className="card kpi kpi-hero" to="/anrufe">
            <span className="kpi-top">
              Anrufe heute
              <span className="kpi-icon">
                <PhoneCall size={17} />
              </span>
            </span>
            <span className="kpi-value">{dash.calls_today}</span>
            <span className="kpi-foot">
              <strong>{talkedMinutes} Min.</strong> Gespräche übernommen
            </span>
          </Link>
          <Link className="card kpi" to="/anrufe">
            <span className="kpi-top">
              Erreicht
              <span className="kpi-icon">
                <CheckCircle2 size={17} />
              </span>
            </span>
            <span className="kpi-value">{dash.completed}</span>
            <span className="kpi-foot">
              <strong>{reachedRate} %</strong> der Anrufe heute
            </span>
          </Link>
          <Link className="card kpi" to="/aufgaben?filter=geplant">
            <span className="kpi-top">
              Geplant
              <span className="kpi-icon">
                <CalendarClock size={17} />
              </span>
            </span>
            <span className="kpi-value">{dash.scheduled}</span>
            <span className="kpi-foot">{nextPlanned ? `Nächster: ${relativeDateTime(nextPlanned.next_attempt_at ?? nextPlanned.scheduled_at)}` : 'Keine Anrufe geplant'}</span>
          </Link>
          <Link className={`card kpi${dash.needs_staff > 0 ? ' kpi-alert' : ''}`} to="/aufgaben?filter=team">
            <span className="kpi-top">
              Für das Team
              <span className="kpi-icon">
                <Users size={17} />
              </span>
            </span>
            <span className="kpi-value">{dash.needs_staff}</span>
            <span className="kpi-foot">{dash.needs_staff > 0 ? 'Fälle warten auf Ihr Team' : 'Alles erledigt'}</span>
          </Link>
        </div>

        <div className="charts">
          <section className="card" aria-labelledby="chart-week">
            <div className="card-head">
              <h2 id="chart-week">Anrufe der letzten 7 Tage</h2>
              <span className="chip">Täglich</span>
            </div>
            <AreaChart points={week} unit="Anrufe" caption="Anrufe pro Tag, letzte 7 Tage" />
          </section>
          <section className="card" aria-labelledby="chart-outcomes">
            <div className="card-head">
              <h2 id="chart-outcomes">Ergebnisse</h2>
              <span className="chip">7 Tage</span>
            </div>
            {outcomes.length === 0 ? (
              <p className="muted">Noch keine Ergebnisse.</p>
            ) : (
              <ul className="hbars">
                {outcomes.map(([o, n], i) => (
                  <li key={o} className="hbar" title={`${outcomeLabel(o).label}: ${n}`}>
                    <span>{outcomeLabel(o).label}</span>
                    <span className="hbar-value">{n}</span>
                    <span className="hbar-track" aria-hidden="true">
                      <span className={`hbar-fill${i === 0 ? ' strong' : ''}`} style={{ width: `${(n / outMax) * 100}%`, display: 'block' }} />
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>

        <section className="card" aria-labelledby="recent">
          <div className="card-head">
            <h2 id="recent">Letzte Anrufe</h2>
            <Link to="/anrufe" className="small">
              Alle anzeigen
            </Link>
          </div>
          {dash.recent_calls.length === 0 ? (
            <p className="muted">Noch keine Anrufe.</p>
          ) : (
            <ul className="activity">
              {dash.recent_calls.map((c) => {
                const look = callLook(c)
                return (
                  <li key={c.id}>
                    <span className={`activity-icon tone-${look.tone}`} aria-hidden="true">
                      <look.Icon size={18} />
                    </span>
                    <div className="activity-main">
                      <Link to={`/anrufe/${encodeURIComponent(c.id)}`}>{c.patient.full_name}</Link>
                      <div className="activity-meta">
                        {c.scenario.name}
                        <span className={`badge badge-${look.tone}`}>{isRunning(c) ? <span className="pulse">{look.label}</span> : look.label}</span>
                      </div>
                      {c.summary && <p className="activity-summary">{c.summary}</p>}
                    </div>
                    <span className="activity-time">{relativeDateTime(c.started_at)}</span>
                  </li>
                )
              })}
            </ul>
          )}
        </section>
      </div>

      <aside className="dash-side" aria-label="Kalender und anstehende Anrufe">
        <section className="card">
          <MiniCalendar today={today} selected={selected} marked={plannedDays} onSelect={onSelect} />
        </section>
        <div className="stack">
          <h2 className="side-title">
            {selected === today ? 'Heute geplant' : `Geplant am ${shortDay(selected)}`}
            <Link to="/aufgaben?filter=geplant">Alle</Link>
          </h2>
          {dayTasks.length === 0 ? (
            <p className="state">Keine Anrufe an diesem Tag.</p>
          ) : (
            <ul className="upcoming">
              {dayTasks.slice(0, 5).map((t) => (
                <li key={t.id} className={t.attempts > 0 ? 'tone-warn' : t.scenario.kind === 'confirmation' ? 'tone-info' : ''}>
                  <strong>{t.patient.full_name}</strong>
                  <span>
                    {timeShort(t.next_attempt_at ?? t.scheduled_at)} Uhr · {t.scenario.name}
                    {t.attempts > 0 && ` · Versuch ${t.attempts + 1}`}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
        <section className="card team-card" aria-labelledby="team-title">
          <span className="kpi-icon" aria-hidden="true">
            <Headphones size={18} />
          </span>
          <h2 id="team-title">Für Ihr Team</h2>
          <p>{dash.staff_queue.length > 0 ? `${dash.staff_queue.length} Gespräche brauchen einen Menschen.` : 'Keine offenen Fälle. Der Assistent hat alles erledigt.'}</p>
          <FormError error={resolveError} />
          {dash.staff_queue.length > 0 && (
            <ul>
              {dash.staff_queue.slice(0, 3).map((t) => (
                <li key={t.id}>
                  <strong>{t.patient.full_name}</strong>
                  {staffReasonLabel(t.staff_reason)}
                  {t.callback_wish && ` · Rückruf: ${t.callback_wish}`}
                  <br />
                  {t.last_call_id && <Link to={`/anrufe/${encodeURIComponent(t.last_call_id)}`}>Gespräch ansehen</Link>}{' '}
                  ·{' '}
                  <button type="button" className="link-button" onClick={() => onResolve(t.id)}>
                    Erledigt
                  </button>
                </li>
              ))}
            </ul>
          )}
          <Link className="button on-dark" to="/aufgaben?filter=team">
            Alle Fälle ansehen
          </Link>
        </section>
      </aside>
    </div>
  )
}
