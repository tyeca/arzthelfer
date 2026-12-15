import { fireEvent, render, screen } from '@testing-library/react'
import { RouterProvider, createMemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { navItems, routes } from './routes'

function renderAt(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] })
  render(<RouterProvider router={router} />)
  return router
}

describe('app shell', () => {
  it('shows every section of the practice panel in the navigation', () => {
    renderAt('/')
    const nav = screen.getByRole('navigation', { name: 'Hauptnavigation' })
    for (const item of navItems) {
      expect(nav).toHaveTextContent(item.label)
    }
    expect(screen.getByRole('heading', { level: 1, name: 'Dashboard' })).toBeInTheDocument()
  })

  it('navigates to a section', async () => {
    renderAt('/')
    fireEvent.click(screen.getByRole('link', { name: 'Patienten' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Patienten' })).toBeInTheDocument()
  })

  it('shows a not-found page for unknown paths', () => {
    renderAt('/gibt-es-nicht')
    expect(screen.getByRole('heading', { name: 'Seite nicht gefunden' })).toBeInTheDocument()
  })
})
