import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { navItems } from './nav'
import { demoApi, loggedInDemo, renderApp } from './test/render'

describe('login', () => {
  it('sends anonymous users to the login and back to the page they wanted', async () => {
    const { router } = renderApp('/anrufe', demoApi())
    expect(await screen.findByRole('heading', { name: 'Anmelden' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('E-Mail'), { target: { value: 'demo@praxis-sommer.example' } })
    fireEvent.change(screen.getByLabelText('Passwort'), { target: { value: 'demo2026' } })
    fireEvent.click(screen.getByRole('button', { name: 'Anmelden' }))
    expect(await screen.findByRole('heading', { level: 1, name: 'Anrufe' })).toBeInTheDocument()
    expect(router.state.location.pathname).toBe('/anrufe')
  })

  it('shows an error for wrong credentials', async () => {
    renderApp('/', demoApi())
    fireEvent.change(await screen.findByLabelText('E-Mail'), { target: { value: 'demo@praxis-sommer.example' } })
    fireEvent.change(screen.getByLabelText('Passwort'), { target: { value: 'falsch' } })
    fireEvent.click(screen.getByRole('button', { name: 'Anmelden' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('E-Mail oder Passwort ist falsch.')
  })
})

describe('panel', () => {
  afterEach(() => vi.useRealTimers())

  it('shows every section in the navigation and the dashboard figures', async () => {
    renderApp('/', await loggedInDemo())
    const nav = await screen.findByRole('navigation', { name: 'Hauptnavigation' })
    for (const item of navItems) expect(nav).toHaveTextContent(item.label)
    expect(screen.getByRole('heading', { level: 1, name: 'Dashboard' })).toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: 'Für Ihr Team' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Anrufe der letzten 7 Tage' })).toBeInTheDocument()
    expect(screen.getByText(/Demo-Modus/)).toBeInTheDocument()
  })

  it('shows a call with result and transcript', async () => {
    renderApp('/anrufe/c-1-1', await loggedInDemo())
    const transcript = await screen.findByRole('list', { name: 'Gesprächsverlauf' })
    expect(within(transcript).getAllByText('Erika Mustermann').length).toBeGreaterThan(0)
    expect(within(transcript).getAllByText(/KI-Assistent/).length).toBeGreaterThan(0)
    expect(screen.getAllByText('Termin bestätigt').length).toBeGreaterThan(0)
  })

  it('validates and creates a patient', async () => {
    renderApp('/patienten', await loggedInDemo())
    fireEvent.click(await screen.findByRole('button', { name: 'Person anlegen' }))
    const form = screen.getByRole('form', { name: 'Person anlegen' })
    fireEvent.change(within(form).getByLabelText('Vor- und Nachname'), { target: { value: 'Paula Probe' } })
    fireEvent.change(within(form).getByLabelText('Telefonnummer'), { target: { value: '12345' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Speichern' }))
    expect(await within(form).findByRole('alert')).toHaveTextContent('deutsche Telefonnummer')
    fireEvent.change(within(form).getByLabelText('Telefonnummer'), { target: { value: '030 23125 199' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Speichern' }))
    expect(await screen.findByText('Paula Probe')).toBeInTheDocument()
    expect(screen.getByText('+49 30 23125199')).toBeInTheDocument()
  })

  it('plans a call that the simulated assistant then completes', async () => {
    // 11:00 in Berlin, inside the call window. Only Date is faked; timers stay real.
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date('2026-12-16T10:00:00Z'))
    const api = await loggedInDemo()
    renderApp('/aufgaben?neu=1', api)
    const form = await screen.findByRole('form', { name: 'Neuen Anruf planen' })
    await waitFor(() => expect(within(form).getByRole('option', { name: 'Erika Mustermann' })).toBeInTheDocument())
    fireEvent.change(within(form).getByLabelText('Person'), { target: { value: 'p-1' } })
    fireEvent.change(within(form).getByLabelText('Szenario'), { target: { value: 's-reminder' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Anruf planen' }))
    expect(await screen.findByText(/Aufgabe angelegt/)).toBeInTheDocument()

    vi.setSystemTime(new Date('2026-12-16T10:01:00Z'))
    const calls = await api.listCalls()
    const latest = calls.items[0]
    expect(latest.patient.full_name).toBe('Erika Mustermann')
    expect(latest.status).toBe('completed')
    expect(latest.summary).toBeTruthy()
  })

  it('draws the scenario flow and saves retry settings', async () => {
    const api = await loggedInDemo()
    renderApp('/szenarien', api)
    expect(await screen.findByRole('button', { name: /Identität prüfen/ })).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Sprachbarriere/ }))
    expect(screen.getByText(/persönlich zurückruft/)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Pause 1 in Minuten'), { target: { value: '45' } })
    fireEvent.click(screen.getByRole('button', { name: 'Speichern' }))
    expect(await screen.findByText('Gespeichert.')).toBeInTheDocument()
    const s = (await api.listScenarios()).items.find((x) => x.id === 's-reminder')
    expect(s?.definition.settings?.retry_minutes?.[0]).toBe(45)
  })

  it('shows a not-found page for unknown paths', async () => {
    renderApp('/gibt-es-nicht', await loggedInDemo())
    expect(await screen.findByRole('heading', { name: 'Seite nicht gefunden' })).toBeInTheDocument()
  })
})
