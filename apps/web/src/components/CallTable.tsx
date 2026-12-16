import { Link } from 'react-router'
import { callStatusLabels, outcomeLabel } from '../api/labels'
import type { CallSummary } from '../api/types'
import { duration, relativeDateTime } from '../lib/format'
import { Badge } from './ui'

export function CallTable({ calls, caption }: { calls: CallSummary[]; caption: string }) {
  return (
    <div className="table-wrap">
      <table>
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr>
            <th scope="col">Zeit</th>
            <th scope="col">Person</th>
            <th scope="col">Szenario</th>
            <th scope="col">Ergebnis</th>
            <th scope="col">Kurzfassung</th>
            <th scope="col">Dauer</th>
          </tr>
        </thead>
        <tbody>
          {calls.map((c) => {
            const running = c.status === 'dialing' || c.status === 'ringing' || c.status === 'in_progress'
            const o = running ? callStatusLabels[c.status] : outcomeLabel(c.outcome)
            return (
              <tr key={c.id}>
                <td className="nowrap">{relativeDateTime(c.started_at)}</td>
                <td>
                  <Link to={`/anrufe/${encodeURIComponent(c.id)}`}>{c.patient.full_name}</Link>
                  {c.attempt_no > 1 && <span className="muted"> · Versuch {c.attempt_no}</span>}
                </td>
                <td>{c.scenario.name}</td>
                <td>
                  <Badge tone={o.tone}>{running ? <span className="pulse">{o.label}</span> : o.label}</Badge>
                </td>
                <td className="summary-cell">{c.summary ?? <span className="muted">–</span>}</td>
                <td className="nowrap">{duration(c.duration_seconds)}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </div>
  )
}
