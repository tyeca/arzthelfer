import { CheckCircle2, Flag, Headphones, Maximize2, MessageSquare, PhoneOff, UserCheck, Voicemail, X, ZoomIn, ZoomOut } from 'lucide-react'
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useApi } from '../api/context'
import { outcomeLabel, scenarioKindLabels } from '../api/labels'
import type { Scenario, ScenarioScript } from '../api/types'
import { useMe } from '../auth/useAuth'
import { Badge, FormError, LoadState, PageHeader } from '../components/ui'
import { buildFlow, layout, retryText, type FlowNode, type NodeKind, type Placed } from '../lib/flow'
import { useLoad } from '../lib/useLoad'

const iconClass: Record<NodeKind, string> = { start: 'c-team', step: 'c-step', check: 'c-check', ok: 'c-ok', team: 'c-team', end: 'c-end' }

function NodeIcon({ node }: { node: FlowNode }) {
  const props = { size: 16 }
  if (node.id === 'voicemail') return <Voicemail {...props} />
  switch (node.kind) {
    case 'start':
      return <Flag {...props} />
    case 'step':
      return <MessageSquare {...props} />
    case 'check':
      return <UserCheck {...props} />
    case 'ok':
      return <CheckCircle2 {...props} />
    case 'team':
      return <Headphones {...props} />
    case 'end':
      return <PhoneOff {...props} />
  }
}

export function Scenarios() {
  const api = useApi()
  const { data, error, loading, reload } = useLoad(() => api.listScenarios(), [api])
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const items = data?.items ?? []
  const scenario = items.find((s) => s.id === selectedId) ?? items[0] ?? null

  return (
    <>
      <PageHeader title="Szenarien" lead="So führt der Assistent das Gespräch: Schritt für Schritt, mit Übergabe an Ihr Team." />
      <LoadState loading={loading} error={error} empty={items.length === 0} emptyText="Keine Szenarien." onRetry={reload} />
      {items.length > 0 && (
        <div className="scenario-tabs" role="tablist" aria-label="Szenarien">
          {items.map((s) => (
            <button key={s.id} type="button" role="tab" aria-selected={s.id === scenario?.id} className={`scenario-tab${s.id === scenario?.id ? ' active' : ''}`} onClick={() => setSelectedId(s.id)}>
              <span className={`state-dot${s.active ? ' on' : ''}`} aria-label={s.active ? 'aktiv' : 'inaktiv'} />
              {s.name}
            </button>
          ))}
        </div>
      )}
      {scenario && <ScenarioFlow key={scenario.id} scenario={scenario} onSaved={reload} />}
    </>
  )
}

function ScenarioFlow({ scenario, onSaved }: { scenario: Scenario; onSaved: () => void }) {
  const me = useMe()
  const flow = useMemo(() => buildFlow(scenario, me.tenant.name), [scenario, me.tenant.name])
  const { placed, width, height } = useMemo(() => layout(flow), [flow])
  const [selected, setSelected] = useState<string>('task')
  const [zoom, setZoom] = useState(1)
  const box = useRef<HTMLDivElement>(null)
  const current = placed.find((p) => p.node.id === selected)?.node ?? flow

  const fit = () => {
    const el = box.current
    if (!el) return
    // Fit the width, but stay readable: below 50 % the canvas scrolls instead.
    const z = Math.max(0.5, Math.round(Math.min(1, (el.clientWidth - 24) / width) * 100) / 100)
    setZoom(z)
    // Center the flow horizontally when it is wider than the canvas.
    requestAnimationFrame(() => {
      el.scrollLeft = Math.max(0, (width * z - el.clientWidth) / 2)
    })
  }
  useLayoutEffect(fit, [width, height])
  useEffect(() => {
    window.addEventListener('resize', fit)
    return () => window.removeEventListener('resize', fit)
  })

  return (
    <div className="flow-layout">
      <section className="card flow-canvas" aria-label={`Ablauf: ${scenario.name}`}>
        <div className="flow-tools">
          <button type="button" aria-label="Verkleinern" onClick={() => setZoom((z) => Math.max(0.4, +(z - 0.1).toFixed(2)))}>
            <ZoomOut size={16} />
          </button>
          <button type="button" aria-label="Vergrößern" onClick={() => setZoom((z) => Math.min(1.5, +(z + 0.1).toFixed(2)))}>
            <ZoomIn size={16} />
          </button>
          <button type="button" aria-label="Einpassen" onClick={fit}>
            <Maximize2 size={16} />
          </button>
        </div>
        <div className="flow-scroll" ref={box}>
          <div className="flow-size" style={{ width: width * zoom, height: height * zoom }}>
            <div className="flow-stage" style={{ width, height, transform: `scale(${zoom})` }}>
              <svg className="flow-edges" width={width} height={height} aria-hidden="true">
                {placed.filter((p) => p.parent).map((p) => (
                  <Edge key={p.node.id} p={p} />
                ))}
              </svg>
              {placed.map((p) => (
                <NodeCard key={p.node.id} p={p} selected={p.node.id === selected} onSelect={() => setSelected(p.node.id)} />
              ))}
            </div>
          </div>
        </div>
      </section>
      <Config scenario={scenario} node={current} onClose={() => setSelected('task')} onSaved={onSaved} />
    </div>
  )
}

function Edge({ p }: { p: Placed }) {
  const par = p.parent!
  const x1 = par.x + par.w / 2
  const y1 = par.y + par.h
  const x2 = p.x + p.w / 2
  const y2 = p.y
  const my = (y1 + y2) / 2
  const label = p.node.edgeLabel
  const lw = label ? label.length * 6.2 + 16 : 0
  return (
    <g>
      <path d={`M ${x1} ${y1} C ${x1} ${my}, ${x2} ${my}, ${x2} ${y2}`} />
      {label && (
        <g className="edge-label">
          <rect x={x2 - lw / 2} y={y2 - 30} width={lw} height={20} rx={10} />
          <text x={x2} y={y2 - 16} textAnchor="middle">
            {label}
          </text>
        </g>
      )}
    </g>
  )
}

function NodeCard({ p, selected, onSelect }: { p: Placed; selected: boolean; onSelect: () => void }) {
  const n = p.node
  const cls = ['node', n.kind === 'start' && 'start', n.compact && 'compact', selected && 'selected'].filter(Boolean).join(' ')
  return (
    <button type="button" className={cls} style={{ left: p.x, top: p.y, width: p.w, height: p.h }} aria-pressed={selected} onClick={onSelect}>
      {n.kind === 'start' ? (
        <>
          <Flag size={15} aria-hidden="true" /> {n.title}
        </>
      ) : (
        <>
          <span className="node-title">
            <span className={`node-icon ${iconClass[n.kind]}`} aria-hidden="true">
              <NodeIcon node={n} />
            </span>
            {n.title}
          </span>
          {!n.compact && n.desc && <span className="node-desc">{n.desc}</span>}
          {!n.compact && n.meta && (
            <span className="node-meta">
              {n.meta.map((m) => (
                <span key={m}>{m}</span>
              ))}
            </span>
          )}
        </>
      )}
    </button>
  )
}

function Config({ scenario, node, onClose, onSaved }: { scenario: Scenario; node: FlowNode; onClose: () => void; onSaved: () => void }) {
  const api = useApi()
  const me = useMe()
  const canEdit = me.user.role === 'practice_admin'
  const [active, setActive] = useState(scenario.active)
  const [maxAttempts, setMaxAttempts] = useState(scenario.max_attempts ?? 3)
  const [retry, setRetry] = useState<number[]>(scenario.definition.settings?.retry_minutes ?? [30, 120])
  const initialScript: ScenarioScript = { greeting: '', request: '', closing: '', ...scenario.definition.script }
  const [script, setScript] = useState<ScenarioScript>(initialScript)
  const scriptDirty = (['greeting', 'request', 'closing'] as const).some((k) => script[k] !== initialScript[k])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const [saved, setSaved] = useState(false)

  const dirty =
    active !== scenario.active ||
    maxAttempts !== (scenario.max_attempts ?? 3) ||
    retry.join(',') !== (scenario.definition.settings?.retry_minutes ?? [30, 120]).join(',') ||
    scriptDirty

  async function save() {
    setBusy(true)
    setError(null)
    setSaved(false)
    try {
      await api.updateScenario(scenario.id, {
        active,
        max_attempts: maxAttempts,
        retry_minutes: retry,
        ...(scriptDirty && { script: scenario.kind === 'message' ? { greeting: script.greeting, closing: script.closing } : script }),
      })
      setSaved(true)
      onSaved()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }

  return (
    <aside className="card config" aria-label="Konfiguration">
      <div className="config-head">
        <h2>Konfiguration</h2>
        {node.id !== 'task' && (
          <button type="button" className="icon-button" aria-label="Auswahl schließen" onClick={onClose}>
            <X size={16} />
          </button>
        )}
      </div>
      <div className="config-step">
        <span className={`node-icon ${iconClass[node.kind]}`} aria-hidden="true">
          <NodeIcon node={node} />
        </span>
        {node.title}
      </div>
      <h3>Was dieser Schritt tut</h3>
      <p className="config-text">{node.purpose}</p>
      {node.items && node.items.length > 0 && (
        <div className="config-section">
          <h3>Fragen des Assistenten</h3>
          <ul className="config-list">
            {node.items.map((q) => (
              <li key={q}>{q}</li>
            ))}
          </ul>
        </div>
      )}
      {node.outcomes && node.outcomes.length > 0 && (
        <div className="config-section">
          <h3>Ergebnisse in diesem Zweig</h3>
          <div className="badges">
            {node.outcomes.map((o) => {
              const l = outcomeLabel(o)
              return (
                <Badge key={o} tone={l.tone}>
                  {l.label}
                </Badge>
              )
            })}
          </div>
        </div>
      )}

      <div className="config-section">
        <h3>Szenario</h3>
        <p className="muted small">
          {scenarioKindLabels[scenario.kind] ?? scenario.kind} · Version {scenario.version}
        </p>
        <label className="switch">
          Aktiv
          <input type="checkbox" checked={active} disabled={!canEdit} onChange={(e) => setActive(e.target.checked)} />
        </label>
        <label>
          Versuche bei Nichterreichen
          <select value={maxAttempts} disabled={!canEdit} onChange={(e) => setMaxAttempts(Number(e.target.value))}>
            {Array.from({ length: 10 }, (_, i) => i + 1).map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </label>
        <div className="field">
          <span>Wiederholung nach (Minuten)</span>
          <div className="retry-row">
            {retry.map((m, i) => (
              <input
                key={i}
                type="number"
                min={5}
                max={10080}
                step={5}
                aria-label={`Pause ${i + 1} in Minuten`}
                value={m}
                disabled={!canEdit}
                onChange={(e) => setRetry((r) => r.map((v, j) => (j === i ? Number(e.target.value) : v)))}
              />
            ))}
            {canEdit && retry.length < 10 && (
              <button type="button" className="button small" onClick={() => setRetry((r) => [...r, r[r.length - 1] ?? 60])}>
                +
              </button>
            )}
            {canEdit && retry.length > 1 && (
              <button type="button" className="button small" onClick={() => setRetry((r) => r.slice(0, -1))} aria-label="Letzte Pause entfernen">
                −
              </button>
            )}
          </div>
          <span className="hint">Aktuell: {retryText(retry)}</span>
        </div>
        <div className="config-section">
          <h3>Gesprächstexte</h3>
          <p className="muted small">
            Auf Deutsch schreiben. Spricht die Person Englisch, Russisch oder Türkisch, sagt der Assistent dasselbe in ihrer Sprache. Platzhalter: {'{praxis}'}, {'{patient}'}, im
            Anliegen auch {'{termin}'}. Leeres Feld = Standardtext.
          </p>
          <label>
            Begrüßung (muss sagen, dass ein KI-Assistent anruft)
            <textarea rows={3} maxLength={600} disabled={!canEdit} value={script.greeting} onChange={(e) => setScript((s) => ({ ...s, greeting: e.target.value }))} />
          </label>
          {scenario.kind !== 'message' && (
            <label>
              Anliegen (erst nach bestätigter Identität)
              <textarea rows={4} maxLength={600} disabled={!canEdit} value={script.request} onChange={(e) => setScript((s) => ({ ...s, request: e.target.value }))} />
            </label>
          )}
          <label>
            Verabschiedung
            <textarea rows={2} maxLength={600} disabled={!canEdit} value={script.closing} onChange={(e) => setScript((s) => ({ ...s, closing: e.target.value }))} />
          </label>
        </div>
        <FormError error={error} />
        {canEdit && (
          <div className="form-actions">
            <button type="button" className="button primary" disabled={!dirty || busy} onClick={() => void save()}>
              {busy ? 'Wird gespeichert …' : 'Speichern'}
            </button>
            {saved && !dirty && (
              <span className="muted small" role="status">
                Gespeichert.
              </span>
            )}
          </div>
        )}
        <p className="muted small">Feste Regeln gelten immer, egal was hier steht: Hinweis auf KI, keine Details vor der Identitätsprüfung, keine medizinischen Auskünfte, Notruf 112.</p>
      </div>
    </aside>
  )
}
