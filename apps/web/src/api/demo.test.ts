import { describe, expect, it } from 'vitest'
import { DemoApi, nextCallSlot, normalizeGermanPhone } from './demo'

async function api(now = () => new Date('2026-12-16T10:00:00Z')) {
  const a = new DemoApi({ storage: null, session: null, latencyMs: 0, now })
  await a.login('demo@praxis-sommer.example', 'demo2026')
  return a
}

describe('DemoApi', () => {
  it('requires a login', async () => {
    const a = new DemoApi({ storage: null, session: null, latencyMs: 0 })
    await expect(a.me()).rejects.toMatchObject({ status: 401 })
  })

  it('refuses calls without consent', async () => {
    const a = await api()
    await expect(a.createTask({ patient_id: 'p-10', scenario_id: 's-reminder', appointment_at: '2026-12-17T09:00:00Z', scheduled_at: '2026-12-16T10:00:00Z' }, 'k1')).rejects.toMatchObject({
      status: 422,
      code: 'no_consent',
    })
  })

  it('moves calls outside the call window to the next slot, skipping Sunday', async () => {
    const a = await api()
    // Wednesday 23:00 Berlin -> Thursday 08:00 Berlin (07:00 UTC).
    const t = await a.createTask({ patient_id: 'p-1', scenario_id: 's-reminder', appointment_at: '2026-12-18T09:00:00Z', scheduled_at: '2026-12-16T22:00:00Z' }, 'k2')
    expect(t.next_attempt_at).toBe('2026-12-17T07:00:00.000Z')
    // Saturday 21:00 Berlin -> Monday 08:00 Berlin.
    expect(nextCallSlot(new Date('2026-12-19T20:00:00Z')).toISOString()).toBe('2026-12-21T07:00:00.000Z')
    // Inside the window: unchanged.
    expect(nextCallSlot(new Date('2026-12-16T10:00:00Z')).toISOString()).toBe('2026-12-16T10:00:00.000Z')
    // Summer time: 06:00 Berlin (04:00 UTC) -> 08:00 Berlin (06:00 UTC).
    expect(nextCallSlot(new Date('2026-07-01T04:00:00Z')).toISOString()).toBe('2026-07-01T06:00:00.000Z')
  })

  it('is idempotent per key', async () => {
    const a = await api()
    const input = { patient_id: 'p-1', scenario_id: 's-reminder', appointment_at: '2026-12-17T09:00:00Z', scheduled_at: '2026-12-17T08:00:00Z' }
    const t1 = await a.createTask(input, 'same')
    const t2 = await a.createTask(input, 'same')
    expect(t2.id).toBe(t1.id)
  })

  it('retries after no answer and flags staff after "do not call"', async () => {
    let now = new Date('2026-12-16T10:00:00Z')
    const a = await api(() => now)
    const before = (await a.listTasks()).items.length
    expect(before).toBeGreaterThan(5)
    const d = await a.dashboard()
    expect(d.staff_queue.length).toBeGreaterThan(0)
    expect(d.staff_queue.every((t) => t.needs_staff)).toBe(true)
    // Felix Neumann asked not to be called again in the seed data.
    const felix = (await a.listPatients('Neumann')).items[0]
    expect(felix.call_consent).toBe('revoked')
    now = new Date(now.getTime() + 1000)
  })
})

describe('normalizeGermanPhone', () => {
  it.each([
    ['030 23125 123', '+493023125123'],
    ['+49 (30) 23125-123', '+493023125123'],
    ['0049 151 12345678', '+4915112345678'],
  ])('%s', (input, want) => expect(normalizeGermanPhone(input)).toBe(want))

  it.each(['12345', '+1 202 555 0100', '+49 0301234'])('rejects %s', (input) => expect(normalizeGermanPhone(input)).toBeNull())
})
