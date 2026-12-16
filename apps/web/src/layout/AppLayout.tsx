import { NavLink, Outlet } from 'react-router'
import { useApi } from '../api/context'
import { useAuth, useMe } from '../auth/useAuth'
import { navItems } from '../nav'

export function AppLayout() {
  const api = useApi()
  const me = useMe()
  const { logout } = useAuth()
  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-name">Arzthelfer AI</span>
          <span className="brand-tagline">{me.tenant.name}</span>
        </div>
        <nav aria-label="Hauptnavigation">
          <ul>
            {navItems.map((item) => (
              <li key={item.path}>
                <NavLink to={item.path} end={item.path === '/'}>
                  {item.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className="sidebar-footer">
          <span className="user-name">{me.user.display_name}</span>
          <span className="user-role">{me.user.role === 'practice_admin' ? 'Praxisleitung' : 'Praxisteam'}</span>
          <button type="button" className="link-button" onClick={() => void logout()}>
            Abmelden
          </button>
        </div>
      </aside>
      <main className="content">
        {api.mode === 'demo' && (
          <p className="demo-banner" role="note">
            Demo-Modus: Alle Personen und Gespräche sind frei erfunden. Es werden keine echten Anrufe geführt.
          </p>
        )}
        <Outlet />
      </main>
    </div>
  )
}
