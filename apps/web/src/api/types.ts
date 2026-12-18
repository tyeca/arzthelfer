// Types of the /v1 panel API. Contract: docs/api-panel-v1.md.
// Keep both in sync: a field change in the api is a change here too.

export type Role = 'practice_admin' | 'staff'

export interface User {
  id: string
  email: string
  display_name: string
  role: Role
}

export interface Tenant {
  id: string
  name: string
  timezone: string
  call_window_start: string // "08:00"
  call_window_end: string // "20:00"
}

export interface Me {
  user: User
  tenant: Tenant
}

export type CallConsent = 'unknown' | 'granted' | 'revoked'

export interface Patient {
  id: string
  full_name: string
  phone: string // E.164
  preferred_language: string
  call_consent: CallConsent
  call_consent_at: string | null
  external_ref: string | null
  created_at: string
}

export type ConsentSource = 'paper' | 'verbal' | 'online' | 'patient_request' | 'call' | 'import'

export interface PatientInput {
  full_name: string
  phone: string
  preferred_language: string
  call_consent: CallConsent
  consent_source?: ConsentSource // how consent was given (api default: paper)
  external_ref?: string | null
}

export type ScenarioKind = 'reminder' | 'confirmation' | 'cancellation' | 'callback' | 'message'

export interface ScenarioDefinition {
  goal: string
  greeting: string
  questions: string[]
  handoff: string
  allowed_outcomes: string[]
  settings?: { retry_minutes?: number[] }
  /** What the assistant says (German; spoken in the call language). The api returns the effective texts. */
  script?: ScenarioScript
}

export interface ScenarioScript {
  greeting: string
  request: string
  closing: string
}

export interface Scenario {
  id: string
  key: string
  version: number
  name: string
  kind: ScenarioKind
  active: boolean
  max_attempts?: number
  definition: ScenarioDefinition
  updated_at: string
}

export interface Ref {
  id: string
  full_name: string
}

export interface ScenarioRef {
  id: string
  name: string
  kind: ScenarioKind
}

export type TaskStatus = 'pending' | 'queued' | 'in_progress' | 'completed' | 'failed' | 'cancelled'

export interface Task {
  id: string
  patient: Ref
  scenario: ScenarioRef
  status: TaskStatus
  appointment_at: string | null
  scheduled_at: string
  next_attempt_at: string | null
  attempts: number
  max_attempts: number
  outcome: string | null
  needs_staff: boolean
  staff_reason: string | null
  callback_wish: string | null
  summary: string | null // of the latest attempt
  last_call_id: string | null
  resolved_at: string | null
  message?: string | null // scenario "message" only
  created_at: string
}

export interface TaskInput {
  patient_id: string
  scenario_id: string
  appointment_at?: string | null
  scheduled_at: string
  max_attempts?: number
  message?: string
}

export type CallStatus = 'dialing' | 'ringing' | 'in_progress' | 'completed' | 'no_answer' | 'busy' | 'failed'

export interface CallSummary {
  id: string
  task_id: string
  attempt_no: number
  patient: Ref
  scenario: ScenarioRef
  status: CallStatus
  outcome: string | null
  patient_verified: boolean
  summary: string | null
  started_at: string
  answered_at: string | null
  ended_at: string | null
  duration_seconds: number | null
}

export interface TranscriptLine {
  role: 'assistant' | 'patient'
  text: string
  at: string
}

export interface CallDetail extends CallSummary {
  callback_wish: string | null
  transcript: TranscriptLine[]
}

export interface Dashboard {
  calls_today: number
  scheduled: number
  completed: number
  failed: number
  needs_staff: number
  recent_calls: CallSummary[]
  staff_queue: Task[]
}

export interface Page<T> {
  items: T[]
  next_cursor: string | null
}

export interface TaskFilter {
  status?: TaskStatus // the api also accepts "a,b"
  needs_staff?: boolean
}

export interface CallFilter {
  outcome?: string
  task_id?: string
  limit?: number
}

export interface ScenarioUpdate {
  active?: boolean
  max_attempts?: number
  retry_minutes?: number[]
  /** An empty string restores the built-in wording. */
  script?: Partial<ScenarioScript>
}

// Everything the panel needs from the backend. Implemented by HttpApi (real
// /v1) and DemoApi (fictitious data in the browser, for demos without a server).
export interface Api {
  readonly mode: 'http' | 'demo'
  login(email: string, password: string): Promise<Me>
  logout(): Promise<void>
  me(): Promise<Me>
  dashboard(): Promise<Dashboard>
  listPatients(query?: string): Promise<Page<Patient>>
  createPatient(input: PatientInput): Promise<Patient>
  updatePatient(id: string, input: Partial<PatientInput>): Promise<Patient>
  deletePatient(id: string): Promise<void>
  listScenarios(): Promise<Page<Scenario>>
  updateScenario(id: string, patch: ScenarioUpdate): Promise<Scenario>
  listTasks(filter?: TaskFilter): Promise<Page<Task>>
  createTask(input: TaskInput, idempotencyKey: string): Promise<Task>
  cancelTask(id: string): Promise<Task>
  resolveTask(id: string): Promise<Task>
  listCalls(filter?: CallFilter): Promise<Page<CallSummary>>
  getCall(id: string): Promise<CallDetail>
}
