import { createContext } from 'react'
import type { Me } from '../api/types'

export type AuthState = { status: 'loading' } | { status: 'anonymous'; expired?: boolean } | { status: 'authenticated'; me: Me }

export interface AuthValue {
  state: AuthState
  login: (email: string, password: string) => Promise<void>
  logout: () => Promise<void>
  sessionExpired: () => void
}

export const AuthContext = createContext<AuthValue | null>(null)
