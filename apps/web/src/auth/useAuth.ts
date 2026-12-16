import { useContext } from 'react'
import type { Me } from '../api/types'
import { AuthContext, type AuthValue } from './AuthContext'

export function useAuth(): AuthValue {
  const v = useContext(AuthContext)
  if (!v) throw new Error('useAuth outside AuthProvider')
  return v
}

// Only inside RequireAuth.
export function useMe(): Me {
  const { state } = useAuth()
  if (state.status !== 'authenticated') throw new Error('useMe without session')
  return state.me
}
