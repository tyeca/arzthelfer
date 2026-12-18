import { ApiError } from './errors'
import type { Api, CallDetail, CallFilter, CallSummary, Dashboard, Me, Page, Patient, PatientInput, Scenario, ScenarioUpdate, Task, TaskFilter, TaskInput } from './types'

// Same-origin requests only: app.<domain>/v1 is proxied to the api, so the
// session cookie (HttpOnly, SameSite=Strict) is sent and CSP stays
// connect-src 'self'. No token is ever stored in JS-readable storage.
export class HttpApi implements Api {
  readonly mode = 'http' as const
  private readonly base: string

  constructor(base = '/v1') {
    this.base = base
  }

  private async request<T>(method: string, path: string, body?: unknown, headers: Record<string, string> = {}): Promise<T> {
    const init: RequestInit = {
      method,
      credentials: 'same-origin',
      headers: {
        Accept: 'application/json',
        // CSRF guard: the api rejects mutating requests without it.
        'X-Requested-With': 'arzthelfer',
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
        ...headers,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
      cache: 'no-store',
    }
    const res = await fetch(this.base + path, init)
    if (res.status === 204) return undefined as T
    const text = await res.text()
    let data: unknown = undefined
    if (text) {
      try {
        data = JSON.parse(text)
      } catch {
        data = undefined
      }
    }
    if (!res.ok) {
      const { code, message } = parseError(data)
      throw new ApiError(res.status, code, message)
    }
    return data as T
  }

  login(email: string, password: string) {
    return this.request<Me>('POST', '/auth/login', { email, password })
  }
  logout() {
    return this.request<void>('POST', '/auth/logout')
  }
  me() {
    return this.request<Me>('GET', '/me')
  }
  dashboard() {
    return this.request<Dashboard>('GET', '/dashboard')
  }
  listPatients(query?: string) {
    return this.request<Page<Patient>>('GET', '/patients' + qs({ query }))
  }
  createPatient(input: PatientInput) {
    return this.request<Patient>('POST', '/patients', input)
  }
  updatePatient(id: string, input: Partial<PatientInput>) {
    return this.request<Patient>('PATCH', `/patients/${enc(id)}`, input)
  }
  deletePatient(id: string) {
    return this.request<void>('DELETE', `/patients/${enc(id)}`)
  }
  listScenarios() {
    return this.request<Page<Scenario>>('GET', '/scenarios')
  }
  updateScenario(id: string, patch: ScenarioUpdate) {
    return this.request<Scenario>('PATCH', `/scenarios/${enc(id)}`, patch)
  }
  listTasks(filter: TaskFilter = {}) {
    return this.request<Page<Task>>('GET', '/tasks' + qs({ status: filter.status, needs_staff: filter.needs_staff ? 'true' : undefined }))
  }
  createTask(input: TaskInput, idempotencyKey: string) {
    return this.request<Task>('POST', '/tasks', input, { 'Idempotency-Key': idempotencyKey })
  }
  cancelTask(id: string) {
    return this.request<Task>('POST', `/tasks/${enc(id)}/cancel`)
  }
  resolveTask(id: string) {
    return this.request<Task>('POST', `/tasks/${enc(id)}/resolve`)
  }
  listCalls(filter: CallFilter = {}) {
    return this.request<Page<CallSummary>>('GET', '/calls' + qs({ outcome: filter.outcome, task_id: filter.task_id, limit: filter.limit ? String(filter.limit) : undefined }))
  }
  getCall(id: string) {
    return this.request<CallDetail>('GET', `/calls/${enc(id)}`)
  }
}

function enc(s: string) {
  return encodeURIComponent(s)
}

function qs(params: Record<string, string | undefined>): string {
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) if (v) p.set(k, v)
  const s = p.toString()
  return s ? `?${s}` : ''
}

export function parseError(data: unknown): { code: string; message: string } {
  if (data && typeof data === 'object' && 'error' in data) {
    const e = (data as { error: unknown }).error
    if (typeof e === 'string') return { code: 'error', message: e }
    if (e && typeof e === 'object') {
      const o = e as { code?: unknown; message?: unknown }
      return { code: typeof o.code === 'string' ? o.code : 'error', message: typeof o.message === 'string' ? o.message : '' }
    }
  }
  return { code: 'error', message: '' }
}
