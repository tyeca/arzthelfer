import { render } from '@testing-library/react'
import { RouterProvider, createMemoryRouter } from 'react-router'
import { ApiContext } from '../api/context'
import { DemoApi, type DemoOptions } from '../api/demo'
import type { Api } from '../api/types'
import { AuthProvider } from '../auth/AuthProvider'
import { routes } from '../routes'

export function demoApi(opts: DemoOptions = {}) {
  return new DemoApi({ storage: null, session: null, latencyMs: 0, ...opts })
}

export function renderApp(path: string, api: Api = demoApi()) {
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(
    <ApiContext.Provider value={api}>
      <AuthProvider>
        <RouterProvider router={router} />
      </AuthProvider>
    </ApiContext.Provider>,
  )
  return { router, api }
}

export async function loggedInDemo(opts: DemoOptions = {}) {
  const api = demoApi(opts)
  await api.login('demo@praxis-sommer.example', 'demo2026')
  return api
}
