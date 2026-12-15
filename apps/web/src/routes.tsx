import type { RouteObject } from 'react-router'
import { AppLayout } from './layout/AppLayout'
import { Dashboard } from './pages/Dashboard'
import { NotFound } from './pages/NotFound'
import { Placeholder } from './pages/Placeholder'

export interface NavItem {
  path: string
  label: string
  description: string
}

// Sections of the practice panel (concept, chapter 7). The UI language is German.
export const navItems: NavItem[] = [
  { path: '/', label: 'Dashboard', description: 'Anrufe heute, geplante und fehlgeschlagene Anrufe, Fälle für das Team.' },
  { path: '/patienten', label: 'Patienten', description: 'Patientinnen und Patienten mit Telefonnummer, Sprache und Einwilligung.' },
  { path: '/aufgaben', label: 'Aufgaben', description: 'Anrufaufgaben anlegen, planen, abbrechen und Versuche einsehen.' },
  { path: '/anrufe', label: 'Anrufe', description: 'Verlauf aller Anrufe mit Status, Ergebnis und Kurzfassung.' },
  { path: '/szenarien', label: 'Szenarien', description: 'Gesprächsszenarien: Ziel, Begrüßung, Fragen und Übergabe an das Team.' },
  { path: '/mitarbeiter', label: 'Mitarbeiter', description: 'Teammitglieder und Zugriffsrechte.' },
  { path: '/einstellungen', label: 'Einstellungen', description: 'Praxisdaten, Zeitzone, Anrufzeiten und Wiederholungsregeln.' },
]

export const routes: RouteObject[] = [
  {
    path: '/',
    element: <AppLayout />,
    children: [
      { index: true, element: <Dashboard /> },
      ...navItems
        .filter((n) => n.path !== '/')
        .map((n) => ({ path: n.path.slice(1), element: <Placeholder title={n.label} description={n.description} /> })),
      { path: '*', element: <NotFound /> },
    ],
  },
]
