import { UserPlus } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router'
import { useApi } from '../api/context'
import { consentLabels, consentSourceLabels, languageLabels } from '../api/labels'
import type { CallConsent, ConsentSource, Patient, PatientInput } from '../api/types'
import { Avatar, Badge, FormError, LoadState, PageHeader } from '../components/ui'
import { phone } from '../lib/format'
import { useLoad } from '../lib/useLoad'

export function Patients() {
  const api = useApi()
  const [params] = useSearchParams()
  const initial = params.get('q') ?? ''
  const [query, setQuery] = useState(initial)
  const [debounced, setDebounced] = useState(initial)
  const [editing, setEditing] = useState<Patient | 'new' | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null)
  const [actionError, setActionError] = useState<unknown>(null)

  useEffect(() => {
    const id = setTimeout(() => setDebounced(query), 250)
    return () => clearTimeout(id)
  }, [query])

  const { data, error, loading, reload } = useLoad(() => api.listPatients(debounced || undefined), [api, debounced])

  async function remove(id: string) {
    setActionError(null)
    try {
      await api.deletePatient(id)
      setConfirmDelete(null)
      reload()
    } catch (e) {
      setActionError(e)
    }
  }

  return (
    <div className="stack">
      <PageHeader
        title="Patienten"
        lead="Nur Personen mit Einwilligung in Anrufe durch den KI-Assistenten werden angerufen."
        actions={
          editing === null && (
            <button type="button" className="button primary" onClick={() => setEditing('new')}>
              <UserPlus size={16} aria-hidden="true" /> Person anlegen
            </button>
          )
        }
      />
      {editing !== null && (
        <PatientForm
          key={editing === 'new' ? 'new' : editing.id}
          patient={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null)
            reload()
          }}
        />
      )}
      <div className="toolbar">
        <label>
          Suche
          <input type="search" placeholder="Name oder Telefonnummer" value={query} onChange={(e) => setQuery(e.target.value)} />
        </label>
      </div>
      <FormError error={actionError} />
      <LoadState loading={loading} error={error} empty={data?.items.length === 0} emptyText={debounced ? 'Keine Treffer.' : 'Noch keine Personen angelegt.'} onRetry={reload} />
      {data && data.items.length > 0 && (
        <div className="card table-card">
          <table>
            <caption className="sr-only">Patienten</caption>
            <thead>
              <tr>
                <th scope="col">Name</th>
                <th scope="col">Telefon</th>
                <th scope="col">Sprache</th>
                <th scope="col">Einwilligung</th>
                <th scope="col">
                  <span className="sr-only">Aktionen</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((p) => {
                const c = consentLabels[p.call_consent]
                return (
                  <tr key={p.id}>
                    <td>
                      <span className="person">
                        <Avatar name={p.full_name} small />
                        <span className="person-text">
                          {p.full_name}
                          {p.external_ref && <span>PVS {p.external_ref}</span>}
                        </span>
                      </span>
                    </td>
                    <td className="nowrap">{phone(p.phone)}</td>
                    <td>{languageLabels[p.preferred_language] ?? p.preferred_language}</td>
                    <td>
                      <Badge tone={c.tone}>{c.label}</Badge>
                    </td>
                    <td className="row-actions">
                      {p.call_consent === 'granted' && <Link to={`/aufgaben?neu=1&patient=${encodeURIComponent(p.id)}`}>Anruf planen</Link>}
                      <button type="button" className="link-button" onClick={() => setEditing(p)}>
                        Bearbeiten
                      </button>
                      {confirmDelete === p.id ? (
                        <>
                          <button type="button" className="link-button danger" onClick={() => void remove(p.id)}>
                            Wirklich löschen
                          </button>
                          <button type="button" className="link-button" onClick={() => setConfirmDelete(null)}>
                            Nein
                          </button>
                        </>
                      ) : (
                        <button type="button" className="link-button danger" onClick={() => setConfirmDelete(p.id)}>
                          Löschen
                        </button>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function PatientForm({ patient, onClose, onSaved }: { patient: Patient | null; onClose: () => void; onSaved: () => void }) {
  const api = useApi()
  const [form, setForm] = useState<PatientInput>(() => ({
    full_name: patient?.full_name ?? '',
    phone: patient?.phone ?? '',
    preferred_language: patient?.preferred_language ?? 'de',
    call_consent: patient?.call_consent ?? 'unknown',
    consent_source: 'paper',
    external_ref: patient?.external_ref ?? '',
  }))
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  function set<K extends keyof PatientInput>(k: K, v: PatientInput[K]) {
    setForm((f) => ({ ...f, [k]: v }))
  }

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const consentChanged = !patient || patient.call_consent !== form.call_consent
      const input: PatientInput = {
        ...form,
        external_ref: form.external_ref || null,
        // Only sent with a new consent decision (the api records it with a timestamp).
        consent_source: consentChanged && form.call_consent === 'granted' ? form.consent_source : undefined,
      }
      if (patient) await api.updatePatient(patient.id, input)
      else await api.createPatient(input)
      onSaved()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card form-panel" onSubmit={onSubmit} aria-label={patient ? 'Person bearbeiten' : 'Person anlegen'}>
      <h2>{patient ? 'Person bearbeiten' : 'Person anlegen'}</h2>
      <div className="form-grid">
        <label>
          Vor- und Nachname
          <input required maxLength={200} autoComplete="off" value={form.full_name} onChange={(e) => set('full_name', e.target.value)} />
        </label>
        <label>
          Telefonnummer
          <input required type="tel" autoComplete="off" placeholder="030 23125 123" value={form.phone} onChange={(e) => set('phone', e.target.value)} />
        </label>
        <div className="field">
          <label htmlFor="patient-language">Bevorzugte Sprache</label>
          <select id="patient-language" aria-describedby="patient-language-hint" value={form.preferred_language} onChange={(e) => set('preferred_language', e.target.value)}>
            {Object.entries(languageLabels).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
          <span className="hint" id="patient-language-hint">
            Der Assistent beginnt auf Deutsch, Englisch, Russisch oder Türkisch (sonst Deutsch) und wechselt, wenn die Person eine dieser Sprachen spricht.
          </span>
        </div>
        <label>
          Einwilligung in KI-Anrufe
          <select value={form.call_consent} onChange={(e) => set('call_consent', e.target.value as CallConsent)}>
            <option value="unknown">Nicht erfragt</option>
            <option value="granted">Erteilt</option>
            <option value="revoked">Widerrufen</option>
          </select>
        </label>
        {form.call_consent === 'granted' && (!patient || patient.call_consent !== 'granted') && (
          <label>
            Wie wurde eingewilligt?
            <select value={form.consent_source} onChange={(e) => set('consent_source', e.target.value as ConsentSource)}>
              {Object.entries(consentSourceLabels).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </label>
        )}
        <label>
          Patientennummer im PVS (optional)
          <input maxLength={200} value={form.external_ref ?? ''} onChange={(e) => set('external_ref', e.target.value)} />
        </label>
      </div>
      <FormError error={error} />
      <div className="form-actions">
        <button type="submit" className="button primary" disabled={busy}>
          {busy ? 'Wird gespeichert …' : 'Speichern'}
        </button>
        <button type="button" className="button" onClick={onClose}>
          Abbrechen
        </button>
      </div>
    </form>
  )
}
