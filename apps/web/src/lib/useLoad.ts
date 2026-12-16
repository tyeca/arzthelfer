import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { isUnauthorized } from '../api/errors'
import { useAuth } from '../auth/useAuth'

export interface Loaded<T> {
  data: T | null
  error: unknown
  loading: boolean
  reload: () => void
}

// Loads data on mount and whenever deps change; optional polling keeps lists
// with running calls fresh. A 401 sends the user back to the login.
export function useLoad<T>(fn: () => Promise<T>, deps: unknown[], pollMs?: number): Loaded<T> {
  const { sessionExpired } = useAuth()
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [settled, setSettled] = useState(false)
  const [tick, setTick] = useState(0)
  const fnRef = useRef(fn)
  useLayoutEffect(() => {
    fnRef.current = fn
  })

  useEffect(() => {
    let alive = true
    fnRef.current().then(
      (d) => {
        if (!alive) return
        setData(d)
        setError(null)
        setSettled(true)
      },
      (e: unknown) => {
        if (!alive) return
        if (isUnauthorized(e)) sessionExpired()
        setError(e)
        setSettled(true)
      },
    )
    return () => {
      alive = false
    }
    // Callers pass their own dependency list, like useEffect itself.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])

  useEffect(() => {
    if (!pollMs) return
    const id = setInterval(() => {
      if (typeof document === 'undefined' || document.visibilityState !== 'hidden') setTick((t) => t + 1)
    }, pollMs)
    return () => clearInterval(id)
  }, [pollMs])

  const reload = useCallback(() => setTick((t) => t + 1), [])
  // Previous data stays visible while a reload or a new filter loads.
  return { data, error, loading: !settled, reload }
}
