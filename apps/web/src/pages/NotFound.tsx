import { Link } from 'react-router'

export function NotFound() {
  return (
    <section className="card">
      <h1>Seite nicht gefunden</h1>
      <p>
        <Link to="/">Zurück zum Dashboard</Link>
      </p>
    </section>
  )
}
