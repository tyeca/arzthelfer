import { Info, LogOut } from 'lucide-react'
import { useMemo } from 'react'
import { NavLink, Outlet } from 'react-router'
import { useApi } from '../api/context'
import { useAuth, useMe } from '../auth/useAuth'
import { Logo } from '../components/Logo'
import { ShellContext } from '../lib/shell'
import { useLoad } from '../lib/useLoad'
import { navItems } from '../nav'

export function AppLayout() {
  const api = useApi()
  const me = useMe()
  const { logout } = useAuth()
  const dash = useLoad(() => api.dashboard(), [api], 30_000)
  const needsStaff = dash.data?.needs_staff ?? 0
  const shell = useMemo(() => ({ needsStaff, refresh: dash.reload }), [needsStaff, dash.reload])

  return (
    <ShellContext.Provider value={shell}>
      <div className="shell">
        <aside className="sidebar">
          <Logo />
          <nav aria-label="Hauptnavigation">
            <ul>
              {navItems.map((item) => (
                <li key={item.path}>
                  <NavLink to={item.path} end={item.path === '/'}>
                    <item.icon size={18} aria-hidden="true" />
                    {item.label}
                    {item.path === '/aufgaben' && needsStaff > 0 && (
                      <span className="nav-count" aria-label={`${needsStaff} für das Team`}>
                        {needsStaff}
                      </span>
                    )}
                  </NavLink>
                </li>
              ))}
            </ul>
          </nav>
          <div className="sidebar-footer">
            <div className="practice-card">
              <strong>{me.tenant.name}</strong>
              <span>
                Anrufzeiten {me.tenant.call_window_start}–{me.tenant.call_window_end} Uhr
              </span>
            </div>
            <button type="button" className="logout" onClick={() => void logout()}>
              <LogOut size={17} aria-hidden="true" /> Abmelden
            </button>
          </div>
        </aside>
        <div className="main">
          {api.mode === 'demo' && (
            <p className="demo-banner" role="note">
              <Info size={16} aria-hidden="true" /> Demo-Modus: Alle Personen und Gespräche sind frei erfunden. Es werden keine echten Anrufe geführt.
            </p>
          )}
          <Outlet />
        </div>
      </div>
    </ShellContext.Provider>
  )
}
