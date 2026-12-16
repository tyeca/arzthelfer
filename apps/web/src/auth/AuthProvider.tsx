import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { isUnauthorized } from '../api/errors'
import { useApi } from '../api/context'
import { setTimeZone } from '../lib/format'
import { AuthContext, type AuthState, type AuthValue } from './AuthContext'

export function AuthProvider({ children }: { children: ReactNode }) {
  const api = useApi()
  const [state, setState] = useState<AuthState>({ status: 'loading' })

  useEffect(() => {
    let alive = true
    api.me().then(
      (me) => {
        if (!alive) return
        setTimeZone(me.tenant.timezone)
        setState({ status: 'authenticated', me })
      },
      (e: unknown) => {
        if (!alive) return
        // Not logged in, or the api is unreachable: both show the login.
        void isUnauthorized(e)
        setState({ status: 'anonymous' })
      },
    )
    return () => {
      alive = false
    }
  }, [api])

  const login = useCallback(
    async (email: string, password: string) => {
      const me = await api.login(email, password)
      setTimeZone(me.tenant.timezone)
      setState({ status: 'authenticated', me })
    },
    [api],
  )

  const logout = useCallback(async () => {
    try {
      await api.logout()
    } finally {
      setState({ status: 'anonymous' })
    }
  }, [api])

  const sessionExpired = useCallback(() => setState({ status: 'anonymous', expired: true }), [])

  const value = useMemo<AuthValue>(() => ({ state, login, logout, sessionExpired }), [state, login, logout, sessionExpired])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
