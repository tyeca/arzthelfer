import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from './errors'
import { HttpApi } from './http'

afterEach(() => vi.unstubAllGlobals())

function stubFetch(status: number, body: unknown) {
  const fn = vi.fn(async (_url: string, _init?: RequestInit) => new Response(body === undefined ? null : JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', fn)
  return fn
}

describe('HttpApi', () => {
  it('sends same-origin requests with the CSRF header and the idempotency key', async () => {
    const fetch = stubFetch(200, { id: 't1' })
    await new HttpApi('/v1').createTask({ patient_id: 'p', scenario_id: 's', scheduled_at: '2026-12-16T10:00:00Z' }, 'key-1')
    const [url, init] = fetch.mock.calls[0]
    expect(url).toBe('/v1/tasks')
    expect(init?.method).toBe('POST')
    expect(init?.credentials).toBe('same-origin')
    const headers = init?.headers as Record<string, string>
    expect(headers['X-Requested-With']).toBe('arzthelfer')
    expect(headers['Idempotency-Key']).toBe('key-1')
  })

  it('encodes ids and query parameters', async () => {
    const fetch = stubFetch(200, { items: [], next_cursor: null })
    await new HttpApi('/v1').listTasks({ status: 'pending', needs_staff: true })
    await new HttpApi('/v1').getCall('a/b')
    expect(fetch.mock.calls[0][0]).toBe('/v1/tasks?status=pending&needs_staff=true')
    expect(fetch.mock.calls[1][0]).toBe('/v1/calls/a%2Fb')
  })

  it('parses both error formats', async () => {
    stubFetch(422, { error: { code: 'no_consent', message: 'Ohne Einwilligung' } })
    await expect(new HttpApi().listPatients()).rejects.toMatchObject({ status: 422, code: 'no_consent', message: 'Ohne Einwilligung' })
    stubFetch(401, { error: 'unauthorized' })
    const err = await new HttpApi().me().catch((e: unknown) => e)
    expect(err).toBeInstanceOf(ApiError)
    expect((err as ApiError).status).toBe(401)
  })

  it('handles 204 without a body', async () => {
    stubFetch(204, undefined)
    await expect(new HttpApi().logout()).resolves.toBeUndefined()
  })
})
