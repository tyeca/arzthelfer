import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useAuth } from './useAuth'

export function RequireAuth({ children }: { children: ReactNode }) {
  const { state } = useAuth()
  const location = useLocation()
  if (state.status === 'loading') return <p className="state" role="status">Wird geladen …</p>
  if (state.status === 'anonymous') return <Navigate to="/anmelden" replace state={{ from: location.pathname + location.search }} />
  return children
}
