import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { RouterProvider, createBrowserRouter } from 'react-router'
import { ApiContext } from './api/context'
import { createApi } from './api/create'
import { AuthProvider } from './auth/AuthProvider'
import { routes } from './routes'
import './index.css'

const api = createApi()
const router = createBrowserRouter(routes)

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ApiContext.Provider value={api}>
      <AuthProvider>
        <RouterProvider router={router} />
      </AuthProvider>
    </ApiContext.Provider>
  </StrictMode>,
)
