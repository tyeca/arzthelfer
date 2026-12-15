import { NavLink, Outlet } from 'react-router'
import { navItems } from '../routes'

export function AppLayout() {
  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-name">Arzthelfer AI</span>
          <span className="brand-tagline">Telefonassistent für Arztpraxen</span>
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
      </aside>
      <main className="content">
        <Outlet />
      </main>
    </div>
  )
}
