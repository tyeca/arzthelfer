import { LayoutDashboard, ListChecks, PhoneCall, Settings, Users, Workflow, type LucideIcon } from 'lucide-react'

export interface NavItem {
  path: string
  label: string
  icon: LucideIcon
}

// Sections of the practice panel (concept, chapter 7). The UI language is German.
export const navItems: NavItem[] = [
  { path: '/', label: 'Dashboard', icon: LayoutDashboard },
  { path: '/aufgaben', label: 'Aufgaben', icon: ListChecks },
  { path: '/anrufe', label: 'Anrufe', icon: PhoneCall },
  { path: '/patienten', label: 'Patienten', icon: Users },
  { path: '/szenarien', label: 'Szenarien', icon: Workflow },
  { path: '/einstellungen', label: 'Einstellungen', icon: Settings },
]
