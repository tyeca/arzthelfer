import { createContext, useContext } from 'react'

export interface ShellValue {
  needsStaff: number
  refresh: () => void
}

export const ShellContext = createContext<ShellValue>({ needsStaff: 0, refresh: () => {} })

export function useShell() {
  return useContext(ShellContext)
}

export function initials(name: string): string {
  const parts = name
    .replace(/^(Dr\.|Prof\.)\s+/i, '')
    .trim()
    .split(/[\s-]+/)
    .filter(Boolean)
  if (parts.length === 0) return '?'
  const first = parts[0][0] ?? ''
  const last = parts.length > 1 ? (parts[parts.length - 1][0] ?? '') : ''
  return (first + last).toUpperCase()
}
