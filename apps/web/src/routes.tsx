import type { RouteObject } from 'react-router'
import { RequireAuth } from './auth/RequireAuth'
import { AppLayout } from './layout/AppLayout'
import { CallDetailPage } from './pages/CallDetail'
import { Calls } from './pages/Calls'
import { Dashboard } from './pages/Dashboard'
import { Login } from './pages/Login'
import { NotFound } from './pages/NotFound'
import { Patients } from './pages/Patients'
import { Scenarios } from './pages/Scenarios'
import { Settings } from './pages/Settings'
import { Tasks } from './pages/Tasks'

export const routes: RouteObject[] = [
  { path: '/anmelden', element: <Login /> },
  {
    path: '/',
    element: (
      <RequireAuth>
        <AppLayout />
      </RequireAuth>
    ),
    children: [
      { index: true, element: <Dashboard /> },
      { path: 'aufgaben', element: <Tasks /> },
      { path: 'anrufe', element: <Calls /> },
      { path: 'anrufe/:id', element: <CallDetailPage /> },
      { path: 'patienten', element: <Patients /> },
      { path: 'szenarien', element: <Scenarios /> },
      { path: 'einstellungen', element: <Settings /> },
      { path: '*', element: <NotFound /> },
    ],
  },
]
