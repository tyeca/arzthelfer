import { ChevronLeft, ChevronRight } from 'lucide-react'
import { useState } from 'react'

const months = ['Januar', 'Februar', 'März', 'April', 'Mai', 'Juni', 'Juli', 'August', 'September', 'Oktober', 'November', 'Dezember']
const dows = ['Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa', 'So']

// Month calendar on day keys ("2026-12-16"), Monday first. Days in `marked`
// get a dot (planned calls).
export function MiniCalendar({ today, selected, marked, onSelect }: { today: string; selected: string; marked: Set<string>; onSelect: (key: string) => void }) {
  const [ym, setYm] = useState(() => selected.slice(0, 7))
  const [y, m] = ym.split('-').map(Number)
  const first = new Date(Date.UTC(y, m - 1, 1))
  const offset = (first.getUTCDay() + 6) % 7
  const cells = Array.from({ length: 42 }, (_, i) => new Date(Date.UTC(y, m - 1, 1 + i - offset)).toISOString().slice(0, 10))
  const rows = cells.slice(35).every((k) => k.slice(0, 7) !== ym) ? cells.slice(0, 35) : cells

  function shift(n: number) {
    const d = new Date(Date.UTC(y, m - 1 + n, 1))
    setYm(d.toISOString().slice(0, 7))
  }

  return (
    <div>
      <div className="calendar-head">
        <h2>
          {months[m - 1]} {y}
        </h2>
        <div className="calendar-nav">
          <button type="button" aria-label="Vorheriger Monat" onClick={() => shift(-1)}>
            <ChevronLeft size={16} />
          </button>
          <button type="button" aria-label="Nächster Monat" onClick={() => shift(1)}>
            <ChevronRight size={16} />
          </button>
        </div>
      </div>
      <div className="calendar-grid" role="grid" aria-label={`${months[m - 1]} ${y}`}>
        {dows.map((d) => (
          <span key={d} className="dow" role="columnheader">
            {d}
          </span>
        ))}
        {rows.map((k) => {
          const cls = ['day', k.slice(0, 7) !== ym && 'outside', k === today && 'today', k === selected && 'selected'].filter(Boolean).join(' ')
          return (
            <button key={k} type="button" role="gridcell" className={cls} aria-selected={k === selected} aria-label={`${Number(k.slice(8))}. ${months[Number(k.slice(5, 7)) - 1]}${marked.has(k) ? ', Anrufe geplant' : ''}`} onClick={() => onSelect(k)}>
              {Number(k.slice(8))}
              {marked.has(k) && <span className="marks" />}
            </button>
          )
        })}
      </div>
    </div>
  )
}
