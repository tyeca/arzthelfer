const tiles = [
  { label: 'Anrufe heute', value: '–' },
  { label: 'Geplant', value: '–' },
  { label: 'Abgeschlossen', value: '–' },
  { label: 'Fehlgeschlagen', value: '–' },
  { label: 'Rückruf durch das Team', value: '–' },
]

export function Dashboard() {
  return (
    <section>
      <h1>Dashboard</h1>
      <p className="lead">Überblick über die Anrufe Ihrer Praxis.</p>
      <div className="tiles">
        {tiles.map((t) => (
          <div className="tile" key={t.label}>
            <span className="tile-value">{t.value}</span>
            <span className="tile-label">{t.label}</span>
          </div>
        ))}
      </div>
      <p className="notice">Die Kennzahlen werden angezeigt, sobald die Anrufdaten angebunden sind (Phase 4).</p>
    </section>
  )
}
