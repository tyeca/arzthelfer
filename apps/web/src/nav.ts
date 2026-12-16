export interface NavItem {
  path: string
  label: string
}

// Sections of the practice panel (concept, chapter 7). The UI language is German.
export const navItems: NavItem[] = [
  { path: '/', label: 'Dashboard' },
  { path: '/aufgaben', label: 'Aufgaben' },
  { path: '/anrufe', label: 'Anrufe' },
  { path: '/patienten', label: 'Patienten' },
  { path: '/szenarien', label: 'Szenarien' },
  { path: '/einstellungen', label: 'Einstellungen' },
]
