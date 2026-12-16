import { useSearchParams } from 'react-router'
import { useApi } from '../api/context'
import { outcomeLabels } from '../api/labels'
import { CallTable } from '../components/CallTable'
import { LoadState, PageHeader } from '../components/ui'
import { useLoad } from '../lib/useLoad'

export function Calls() {
  const api = useApi()
  const [params, setParams] = useSearchParams()
  const outcome = params.get('ergebnis') ?? ''
  const { data, error, loading, reload } = useLoad(() => api.listCalls({ outcome: outcome || undefined }), [api, outcome], 5000)

  return (
    <section>
      <PageHeader title="Anrufe" lead="Alle Gespräche des Assistenten mit Ergebnis, Kurzfassung und Gesprächsverlauf." />
      <div className="toolbar">
        <label>
          Ergebnis
          <select
            value={outcome}
            onChange={(e) => {
              const next = new URLSearchParams(params)
              if (e.target.value) next.set('ergebnis', e.target.value)
              else next.delete('ergebnis')
              setParams(next, { replace: true })
            }}
          >
            <option value="">Alle</option>
            {Object.entries(outcomeLabels).map(([k, v]) => (
              <option key={k} value={k}>
                {v.label}
              </option>
            ))}
          </select>
        </label>
      </div>
      <LoadState loading={loading} error={error} empty={data?.items.length === 0} emptyText="Keine Anrufe gefunden." onRetry={reload} />
      {data && data.items.length > 0 && <CallTable calls={data.items} caption="Anrufe" />}
    </section>
  )
}
