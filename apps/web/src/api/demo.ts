import { buildConversation, silentOutcomes } from './conversation'
import { ApiError } from './errors'
import type {
  Api,
  CallDetail,
  CallFilter,
  CallStatus,
  CallSummary,
  Dashboard,
  Me,
  Page,
  Patient,
  PatientInput,
  Scenario,
  ScenarioUpdate,
  Task,
  TaskFilter,
  TaskInput,
} from './types'

// DemoApi: the whole backend simulated in the browser with fictitious data,
// for demos to practices before the real api is deployed. Nothing leaves the
// browser. Phone numbers are from the range 030 23125 000–999 that the
// Bundesnetzagentur reserves for film and fiction.

export const DEMO_EMAIL = 'demo@praxis-sommer.example'
export const DEMO_PASSWORD = 'demo2026'

const STORAGE_KEY = 'arzthelfer-demo-v1'
const SESSION_KEY = 'arzthelfer-demo-session'
const CALL_SECONDS = 8 // simulated duration of a live demo call
const TZ = 'Europe/Berlin'

interface DemoTask extends Task {
  planned_outcome: string
  message?: string
}

interface DemoState {
  patients: Patient[]
  scenarios: Scenario[]
  tasks: DemoTask[]
  calls: CallDetail[]
  idempotency: Record<string, string>
}

const me: Me = {
  user: { id: 'u-demo', email: DEMO_EMAIL, display_name: 'Anna Keller', role: 'practice_admin' },
  tenant: { id: 't-demo', name: 'Hausarztpraxis Dr. Sommer', timezone: TZ, call_window_start: '08:00', call_window_end: '20:00' },
}

export interface DemoOptions {
  storage?: Storage | null
  session?: Storage | null
  latencyMs?: number
  now?: () => Date
}

export class DemoApi implements Api {
  readonly mode = 'demo' as const
  private state: DemoState
  private readonly storage: Storage | null
  private readonly session: Storage | null
  private readonly latency: number
  private readonly now: () => Date

  constructor(opts: DemoOptions = {}) {
    this.storage = opts.storage === undefined ? safeStorage('localStorage') : opts.storage
    this.session = opts.session === undefined ? safeStorage('sessionStorage') : opts.session
    this.latency = opts.latencyMs ?? 120
    this.now = opts.now ?? (() => new Date())
    this.state = this.load() ?? seed(this.now())
    this.save()
  }

  reset() {
    this.state = seed(this.now())
    this.save()
  }

  private load(): DemoState | null {
    try {
      const raw = this.storage?.getItem(STORAGE_KEY)
      return raw ? (JSON.parse(raw) as DemoState) : null
    } catch {
      return null
    }
  }

  private save() {
    try {
      this.storage?.setItem(STORAGE_KEY, JSON.stringify(this.state))
    } catch {
      // Storage full or disabled: the demo still works in memory.
    }
  }

  private async run<T>(fn: () => T, auth = true): Promise<T> {
    if (this.latency > 0) await new Promise((r) => setTimeout(r, this.latency))
    if (auth && this.session?.getItem(SESSION_KEY) !== '1' && !this.memSession) {
      throw new ApiError(401, 'unauthorized', '')
    }
    this.simulate()
    const out = fn()
    this.save()
    return structuredClone(out)
  }

  private memSession = false

  login(email: string, password: string) {
    return this.run(() => {
      if (email.trim().toLowerCase() !== DEMO_EMAIL || password !== DEMO_PASSWORD) {
        throw new ApiError(401, 'invalid_credentials', 'E-Mail oder Passwort ist falsch.')
      }
      this.memSession = true
      this.session?.setItem(SESSION_KEY, '1')
      return me
    }, false)
  }

  logout() {
    return this.run(() => {
      this.memSession = false
      this.session?.removeItem(SESSION_KEY)
    }, false)
  }

  me() {
    return this.run(() => me)
  }

  dashboard() {
    return this.run((): Dashboard => {
      const startOfDay = berlinStartOfDay(this.now())
      const todayCalls = this.state.calls.filter((c) => new Date(c.started_at) >= startOfDay)
      return {
        calls_today: todayCalls.length,
        scheduled: this.state.tasks.filter((t) => t.status === 'pending' || t.status === 'queued').length,
        completed: todayCalls.filter((c) => c.status === 'completed').length,
        failed: todayCalls.filter((c) => c.status === 'failed' || c.status === 'no_answer' || c.status === 'busy').length,
        needs_staff: this.state.tasks.filter((t) => t.needs_staff).length,
        recent_calls: this.sortedCalls().slice(0, 6).map(summary),
        staff_queue: this.state.tasks.filter((t) => t.needs_staff).map(publicTask),
      }
    })
  }

  listPatients(query?: string) {
    return this.run((): Page<Patient> => {
      const q = (query ?? '').trim().toLowerCase()
      const digits = q.replace(/[^\d]/g, '')
      const items = this.state.patients
        .filter((p) => !q || p.full_name.toLowerCase().includes(q) || (digits.length >= 4 && p.phone.replace(/[^\d]/g, '').includes(digits)))
        .sort((a, b) => lastName(a.full_name).localeCompare(lastName(b.full_name), 'de'))
      return { items, next_cursor: null }
    })
  }

  createPatient(input: PatientInput) {
    return this.run(() => {
      const phone = validatePatient(input)
      if (this.state.patients.some((p) => p.phone === phone)) {
        throw new ApiError(409, 'duplicate_phone', 'Diese Telefonnummer ist bereits einer Person zugeordnet.')
      }
      const now = this.now().toISOString()
      const p: Patient = {
        id: uid('p'),
        full_name: input.full_name.trim(),
        phone,
        preferred_language: input.preferred_language || 'de',
        call_consent: input.call_consent,
        call_consent_at: input.call_consent === 'unknown' ? null : now,
        external_ref: input.external_ref?.trim() || null,
        created_at: now,
      }
      this.state.patients.push(p)
      return p
    })
  }

  updatePatient(id: string, input: Partial<PatientInput>) {
    return this.run(() => {
      const p = this.findPatient(id)
      const merged = { ...p, ...input }
      const phone = validatePatient(merged)
      if (this.state.patients.some((o) => o.id !== id && o.phone === phone)) {
        throw new ApiError(409, 'duplicate_phone', 'Diese Telefonnummer ist bereits einer Person zugeordnet.')
      }
      if (input.call_consent && input.call_consent !== p.call_consent) {
        p.call_consent_at = input.call_consent === 'unknown' ? null : this.now().toISOString()
      }
      Object.assign(p, {
        full_name: merged.full_name.trim(),
        phone,
        preferred_language: merged.preferred_language,
        call_consent: merged.call_consent,
        external_ref: merged.external_ref?.trim() || null,
      })
      this.renamePatientRefs(p)
      return p
    })
  }

  deletePatient(id: string) {
    return this.run(() => {
      this.findPatient(id)
      const taskIds = new Set(this.state.tasks.filter((t) => t.patient.id === id).map((t) => t.id))
      this.state.patients = this.state.patients.filter((p) => p.id !== id)
      this.state.tasks = this.state.tasks.filter((t) => !taskIds.has(t.id))
      this.state.calls = this.state.calls.filter((c) => !taskIds.has(c.task_id))
    })
  }

  listScenarios() {
    return this.run((): Page<Scenario> => ({ items: this.state.scenarios, next_cursor: null }))
  }

  updateScenario(id: string, patch: ScenarioUpdate) {
    return this.run(() => {
      const s = this.state.scenarios.find((x) => x.id === id)
      if (!s) throw new ApiError(404, 'not_found', '')
      if (patch.max_attempts !== undefined) {
        if (patch.max_attempts < 1 || patch.max_attempts > 10) throw new ApiError(422, 'invalid_max_attempts', '')
        s.max_attempts = patch.max_attempts
      }
      if (patch.retry_minutes !== undefined) {
        const r = patch.retry_minutes
        if (r.length < 1 || r.length > 10 || r.some((m) => m < 5 || m > 7 * 24 * 60)) throw new ApiError(422, 'invalid_retry_minutes', '')
        s.definition.settings = { ...s.definition.settings, retry_minutes: r }
      }
      if (patch.script !== undefined) {
        const g = patch.script.greeting
        if (g && !/\b(ki|künstliche[nr]? intelligenz)\b/i.test(g)) throw new ApiError(422, 'script_needs_ai_notice', '')
        const cur = s.definition.script ?? { greeting: '', request: '', closing: '' }
        s.definition.script = { ...cur, ...patch.script }
      }
      if (patch.active !== undefined) s.active = patch.active
      s.updated_at = this.now().toISOString()
      return s
    })
  }

  listTasks(filter: TaskFilter = {}) {
    return this.run((): Page<Task> => {
      const items = this.state.tasks
        .filter((t) => (!filter.status || t.status === filter.status) && (!filter.needs_staff || t.needs_staff))
        .sort((a, b) => b.scheduled_at.localeCompare(a.scheduled_at))
        .map(publicTask)
      return { items, next_cursor: null }
    })
  }

  createTask(input: TaskInput, idempotencyKey: string) {
    return this.run(() => {
      const existing = this.state.idempotency[idempotencyKey]
      if (existing) {
        const t = this.state.tasks.find((x) => x.id === existing)
        if (t) return publicTask(t)
      }
      const p = this.findPatient(input.patient_id)
      const s = this.state.scenarios.find((x) => x.id === input.scenario_id)
      if (!s) throw new ApiError(422, 'invalid_scenario', 'Bitte wählen Sie ein Szenario.')
      if (!s.active) throw new ApiError(422, 'scenario_inactive', 'Dieses Szenario ist deaktiviert.')
      if (p.call_consent !== 'granted') {
        throw new ApiError(422, 'no_consent', 'Ohne Einwilligung der Person darf nicht angerufen werden.')
      }
      if (s.kind !== 'message' && s.kind !== 'callback' && !input.appointment_at) {
        throw new ApiError(422, 'appointment_required', 'Bitte geben Sie den Termin an.')
      }
      if (s.kind === 'message' && !input.message?.trim()) {
        throw new ApiError(422, 'message_required', 'Bitte geben Sie die Nachricht ein.')
      }
      const scheduled = new Date(input.scheduled_at)
      if (Number.isNaN(scheduled.getTime())) throw new ApiError(422, 'invalid_time', 'Ungültiger Zeitpunkt.')
      const now = this.now()
      // Like the api: a call outside the call times moves to the next allowed slot.
      const due = nextCallSlot(scheduled < now ? now : scheduled)
      const t: DemoTask = {
        id: uid('t'),
        patient: { id: p.id, full_name: p.full_name },
        scenario: { id: s.id, name: s.name, kind: s.kind },
        status: 'pending',
        appointment_at: input.appointment_at ?? null,
        scheduled_at: scheduled.toISOString(),
        next_attempt_at: due.toISOString(),
        attempts: 0,
        max_attempts: input.max_attempts ?? 3,
        outcome: null,
        needs_staff: false,
        staff_reason: null,
        callback_wish: null,
        summary: null,
        last_call_id: null,
        resolved_at: null,
        created_at: now.toISOString(),
        planned_outcome: pickOutcome(s.kind, this.state.tasks.length),
        message: input.message?.trim(),
      }
      this.state.tasks.push(t)
      this.state.idempotency[idempotencyKey] = t.id
      return publicTask(t)
    })
  }

  cancelTask(id: string) {
    return this.run(() => {
      const t = this.findTask(id)
      if (t.status !== 'pending' && t.status !== 'queued') {
        throw new ApiError(409, 'not_cancellable', 'Nur geplante Aufgaben können abgebrochen werden.')
      }
      t.status = 'cancelled'
      t.next_attempt_at = null
      return publicTask(t)
    })
  }

  resolveTask(id: string) {
    return this.run(() => {
      const t = this.findTask(id)
      t.needs_staff = false
      t.resolved_at = this.now().toISOString()
      return publicTask(t)
    })
  }

  listCalls(filter: CallFilter = {}) {
    return this.run((): Page<CallSummary> => ({
      items: this.sortedCalls()
        .filter((c) => (!filter.outcome || c.outcome === filter.outcome) && (!filter.task_id || c.task_id === filter.task_id))
        .map(summary),
      next_cursor: null,
    }))
  }

  getCall(id: string) {
    return this.run(() => {
      const c = this.state.calls.find((x) => x.id === id)
      if (!c) throw new ApiError(404, 'not_found', '')
      return c
    })
  }

  // --- simulation -----------------------------------------------------------

  // Advances due tasks: a due task starts a call; after CALL_SECONDS the call
  // ends with the task's planned outcome and a generated transcript.
  private simulate() {
    const now = this.now()
    for (const t of this.state.tasks) {
      if ((t.status === 'pending' || t.status === 'queued') && t.next_attempt_at && new Date(t.next_attempt_at) <= now) {
        this.startCall(t, new Date(t.next_attempt_at))
      }
      if (t.status === 'in_progress' && t.last_call_id) {
        const c = this.state.calls.find((x) => x.id === t.last_call_id)
        if (c && now.getTime() - new Date(c.started_at).getTime() >= CALL_SECONDS * 1000) {
          this.finishCall(t, c)
        }
      }
    }
  }

  private startCall(t: DemoTask, at: Date) {
    t.attempts += 1
    t.status = 'in_progress'
    t.next_attempt_at = null
    const c: CallDetail = {
      id: uid('c'),
      task_id: t.id,
      attempt_no: t.attempts,
      patient: { ...t.patient },
      scenario: { ...t.scenario },
      status: 'in_progress',
      outcome: null,
      patient_verified: false,
      summary: null,
      started_at: at.toISOString(),
      answered_at: at.toISOString(),
      ended_at: null,
      duration_seconds: null,
      callback_wish: null,
      transcript: [],
    }
    this.state.calls.push(c)
    t.last_call_id = c.id
  }

  private finishCall(t: DemoTask, c: CallDetail) {
    // A retry after "no answer" reaches the patient.
    const outcome = t.attempts > 1 && silentOutcomes.has(t.planned_outcome) ? 'confirmed' : t.planned_outcome
    applyOutcome(t, c, outcome, me.tenant.name, new Date(c.started_at))
    if (t.status === 'pending') {
      t.next_attempt_at = nextCallSlot(new Date(this.now().getTime() + 20_000)).toISOString()
    }
    if (outcome === 'do_not_call') {
      const p = this.state.patients.find((x) => x.id === t.patient.id)
      if (p) {
        p.call_consent = 'revoked'
        p.call_consent_at = this.now().toISOString()
      }
    }
  }

  // --- helpers --------------------------------------------------------------

  private sortedCalls() {
    return [...this.state.calls].sort((a, b) => b.started_at.localeCompare(a.started_at))
  }

  private findPatient(id: string) {
    const p = this.state.patients.find((x) => x.id === id)
    if (!p) throw new ApiError(404, 'not_found', '')
    return p
  }

  private findTask(id: string) {
    const t = this.state.tasks.find((x) => x.id === id)
    if (!t) throw new ApiError(404, 'not_found', '')
    return t
  }

  private renamePatientRefs(p: Patient) {
    for (const t of this.state.tasks) if (t.patient.id === p.id) t.patient.full_name = p.full_name
    for (const c of this.state.calls) if (c.patient.id === p.id) c.patient.full_name = p.full_name
  }
}

// Finishes call c of task t with an outcome (shared by seed and simulation).
function applyOutcome(t: DemoTask, c: CallDetail, outcome: string, practice: string, startedAt: Date) {
  const silent = silentOutcomes.has(outcome)
  const status: CallStatus = outcome === 'no_answer' ? 'no_answer' : outcome === 'busy' ? 'busy' : outcome === 'failed' ? 'failed' : 'completed'
  c.status = status
  c.outcome = outcome
  if (silent) {
    c.answered_at = outcome === 'voicemail' ? c.answered_at : null
    c.duration_seconds = outcome === 'voicemail' ? 12 : 0
    c.ended_at = new Date(startedAt.getTime() + (outcome === 'voicemail' ? 12_000 : 30_000)).toISOString()
    c.summary = outcome === 'voicemail' ? 'Mailbox erreicht, keine Nachricht hinterlassen.' : null
  } else {
    const conv = buildConversation({
      kind: t.scenario.kind,
      patientName: t.patient.full_name,
      practiceName: practice,
      appointment: t.appointment_at ? new Date(t.appointment_at) : null,
      message: t.message,
      outcome,
      startedAt,
      timeZone: TZ,
    })
    c.transcript = conv.transcript
    c.summary = conv.summary
    c.callback_wish = conv.callbackWish
    c.patient_verified = conv.patientVerified
    c.duration_seconds = conv.durationSeconds
    c.ended_at = new Date(startedAt.getTime() + conv.durationSeconds * 1000).toISOString()
    t.needs_staff = conv.needsStaff
    t.staff_reason = conv.staffReason
    t.callback_wish = conv.callbackWish
  }
  t.summary = c.summary
  t.outcome = outcome
  if (silent && t.attempts < t.max_attempts) {
    t.status = 'pending'
  } else {
    t.status = status === 'failed' ? 'failed' : 'completed'
    if (silent) {
      t.needs_staff = true
      t.staff_reason = 'unreachable'
    }
  }
}

function publicTask(t: DemoTask): Task {
  const { planned_outcome: _p, message: _m, ...rest } = t
  return rest
}

function summary(c: CallDetail): CallSummary {
  const { transcript: _t, callback_wish: _w, ...rest } = c
  return rest
}

function validatePatient(input: Pick<PatientInput, 'full_name' | 'phone'>): string {
  if (!input.full_name?.trim()) throw new ApiError(422, 'name_required', 'Bitte geben Sie den Namen an.')
  const phone = normalizeGermanPhone(input.phone ?? '')
  if (!phone) {
    throw new ApiError(422, 'invalid_phone', 'Bitte geben Sie eine deutsche Telefonnummer an, z. B. 030 23125 123 oder +49 30 23125123.')
  }
  return phone
}

// Accepts "030 23125 123", "+49 (30) 23125-123", "0049…" and returns E.164,
// or null when it is not a plausible German number.
export function normalizeGermanPhone(raw: string): string | null {
  let s = raw.replace(/[\s()\-/.]/g, '')
  if (s.startsWith('00')) s = '+' + s.slice(2)
  else if (s.startsWith('0')) s = '+49' + s.slice(1)
  if (!/^\+49[1-9]\d{5,13}$/.test(s)) return null
  return s
}

// Next moment inside the call window (08:00–20:00 Berlin, Monday to Saturday).
// Public holidays are left out in the demo; the api skips them.
export function nextCallSlot(d: Date): Date {
  const [sh, sm] = me.tenant.call_window_start.split(':').map(Number)
  const [eh, em] = me.tenant.call_window_end.split(':').map(Number)
  let day = berlinStartOfDay(d)
  for (let i = 0; i < 8; i++) {
    const start = berlinAt(day, sh, sm)
    const end = berlinAt(day, eh, em)
    const sunday = new Intl.DateTimeFormat('en-US', { timeZone: TZ, weekday: 'short' }).format(start) === 'Sun'
    if (!sunday && d < end) return d > start ? d : start
    day = berlinStartOfDay(new Date(day.getTime() + 36 * 3600_000))
  }
  return d
}

// hh:mm Berlin time on the Berlin day that starts at dayStart (DST-safe).
function berlinAt(dayStart: Date, h: number, m: number): Date {
  const guess = new Date(dayStart.getTime() + (h * 60 + m) * 60_000)
  const hm = new Intl.DateTimeFormat('en-GB', { timeZone: TZ, hour: '2-digit', minute: '2-digit', hour12: false }).format(guess).split(':').map(Number)
  const diff = (h * 60 + m - (hm[0] * 60 + hm[1])) * 60_000
  return new Date(guess.getTime() + diff)
}

export function berlinStartOfDay(d: Date): Date {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat('en-US', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
      .formatToParts(d)
      .map((p) => [p.type, p.value]),
  )
  const elapsed = ((Number(parts.hour) % 24) * 3600 + Number(parts.minute) * 60 + Number(parts.second)) * 1000
  return new Date(Math.floor(d.getTime() / 1000) * 1000 - elapsed)
}

function lastName(full: string) {
  const parts = full.trim().split(/\s+/)
  return parts[parts.length - 1] ?? full
}

function pickOutcome(kind: Scenario['kind'], n: number): string {
  if (kind === 'message') return 'message_delivered'
  if (kind === 'callback') return 'callback_requested'
  const cycle = ['confirmed', 'confirmed', 'reschedule_requested', 'confirmed', 'no_answer', 'callback_requested']
  return cycle[n % cycle.length]
}

let counter = 0
function uid(prefix: string): string {
  counter += 1
  const rnd = typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID() : `${Date.now()}-${counter}`
  return `${prefix}-${rnd}`
}

function safeStorage(kind: 'localStorage' | 'sessionStorage'): Storage | null {
  try {
    return typeof window !== 'undefined' ? window[kind] : null
  } catch {
    return null
  }
}

// --- seed data ----------------------------------------------------------------

const seedPatients: [string, string, string, Patient['call_consent']][] = [
  ['Erika Mustermann', '+493023125101', 'de', 'granted'],
  ['Max Mustermann', '+493023125102', 'de', 'granted'],
  ['Helga Brandt', '+493023125103', 'de', 'granted'],
  ['Jürgen Wolff', '+493023125104', 'de', 'granted'],
  ['Sabine Krüger', '+493023125105', 'de', 'granted'],
  ['Mehmet Yılmaz', '+493023125106', 'tr', 'granted'],
  ['Olga Petrowa', '+493023125107', 'ru', 'granted'],
  ['Thomas Becker', '+493023125108', 'de', 'granted'],
  ['Lena Hoffmann', '+493023125109', 'de', 'granted'],
  ['Karl-Heinz Schulte', '+493023125110', 'de', 'unknown'],
  ['Monika Richter', '+493023125111', 'de', 'granted'],
  ['Felix Neumann', '+493023125112', 'de', 'revoked'],
]

function seedScenarios(now: Date): Scenario[] {
  const u = now.toISOString()
  const base = ['confirmed', 'cannot_attend', 'reschedule_requested', 'callback_requested', 'needs_staff', 'wrong_person', 'voicemail', 'language_barrier', 'do_not_call']
  return [
    {
      id: 's-reminder', key: 'reminder', version: 3, name: 'Terminerinnerung (24 h vorher)', kind: 'reminder', active: true, max_attempts: 3, updated_at: u,
      definition: {
        goal: 'Die Patientin bzw. den Patienten an den Termin erinnern und erfragen, ob sie oder er kommt.',
        greeting: 'Guten Tag, hier ist der virtuelle KI-Telefonassistent der {praxis}. Spreche ich mit {name}?',
        questions: ['Passt Ihnen der Termin?', 'Möchten Sie, dass das Team Sie wegen eines neuen Termins zurückruft?'],
        handoff: 'Bei Fragen zu Befunden, Beschwerden oder Notfällen: Rückruf durch das Team anbieten. Bei Notfall auf 112 hinweisen.',
        allowed_outcomes: base,
        settings: { retry_minutes: [30, 120] },
      },
    },
    {
      id: 's-confirmation', key: 'confirmation', version: 1, name: 'Terminbestätigung', kind: 'confirmation', active: true, max_attempts: 3, updated_at: u,
      definition: {
        goal: 'Einen neu vergebenen Termin bestätigen lassen.',
        greeting: 'Guten Tag, hier ist der virtuelle KI-Telefonassistent der {praxis}. Spreche ich mit {name}?',
        questions: ['Können Sie den Termin wahrnehmen?'],
        handoff: 'Wünsche zur Terminänderung notieren, das Team ruft zurück.',
        allowed_outcomes: base,
        settings: { retry_minutes: [60, 240] },
      },
    },
    {
      id: 's-cancellation', key: 'cancellation', version: 1, name: 'Terminabsage durch die Praxis', kind: 'cancellation', active: true, max_attempts: 3, updated_at: u,
      definition: {
        goal: 'Über die Absage informieren und erfragen, ob ein neuer Termin gewünscht ist.',
        greeting: 'Guten Tag, hier ist der virtuelle KI-Telefonassistent der {praxis}. Spreche ich mit {name}?',
        questions: ['Möchten Sie, dass das Team Ihnen einen neuen Termin anbietet?', 'Wann erreicht man Sie am besten?'],
        handoff: 'Rückrufwunsch mit Zeitfenster notieren.',
        allowed_outcomes: base,
        settings: { retry_minutes: [30, 90] },
      },
    },
    {
      id: 's-message', key: 'message', version: 1, name: 'Persönliche Nachricht', kind: 'message', active: false, max_attempts: 2, updated_at: u,
      definition: {
        goal: 'Eine kurze, nicht medizinische Nachricht der Praxis überbringen (z. B. „Ihr Rezept liegt bereit“).',
        greeting: 'Guten Tag, hier ist der virtuelle KI-Telefonassistent der {praxis}. Spreche ich mit {name}?',
        questions: [],
        handoff: 'Keine Befunde oder Diagnosen am Telefon. Bei Fragen: Rückruf durch das Team.',
        allowed_outcomes: ['message_delivered', 'callback_requested', 'wrong_person', 'voicemail', 'language_barrier', 'do_not_call'],
        settings: { retry_minutes: [60] },
      },
    },
  ]
}

// Seed: history relative to now, so "today" on the dashboard is always filled.
export function seed(now: Date): DemoState {
  const created = new Date(now.getTime() - 14 * 86400_000).toISOString()
  const patients: Patient[] = seedPatients.map(([name, phone, lang, consent], i) => ({
    id: `p-${i + 1}`,
    full_name: name,
    phone,
    preferred_language: lang,
    call_consent: consent,
    call_consent_at: consent === 'unknown' ? null : created,
    external_ref: `PVS-${1040 + i}`,
    created_at: created,
  }))
  const scenarios = seedScenarios(now)
  const state: DemoState = { patients, scenarios, tasks: [], calls: [], idempotency: {} }
  const today = berlinStartOfDay(now)
  const h = (dayOffset: number, hour: number, minute = 0) => new Date(today.getTime() + dayOffset * 86400_000 + (hour * 60 + minute) * 60_000)

  // [patient index, scenario, call time, appointment, outcome(s) per attempt]
  const history: [number, string, Date, Date | null, string[]][] = [
    [0, 's-reminder', h(-2, 9, 5), h(-1, 10, 30), ['confirmed']],
    [1, 's-reminder', h(-2, 9, 20), h(-1, 11, 0), ['no_answer', 'confirmed']],
    [2, 's-confirmation', h(-1, 10, 10), h(3, 8, 45), ['confirmed']],
    [3, 's-reminder', h(-1, 11, 0), h(0, 15, 30), ['cannot_attend']],
    [4, 's-cancellation', h(-1, 14, 30), h(1, 9, 0), ['callback_requested']],
    [5, 's-reminder', h(0, 8, 15), h(1, 10, 0), ['confirmed']],
    [6, 's-reminder', h(0, 8, 30), h(1, 11, 30), ['language_barrier']],
    [7, 's-reminder', h(0, 8, 45), h(1, 14, 0), ['reschedule_requested']],
    [8, 's-confirmation', h(0, 9, 0), h(5, 16, 15), ['confirmed']],
    [10, 's-reminder', h(0, 9, 10), h(1, 9, 30), ['busy']],
    [11, 's-reminder', h(-3, 10, 0), h(-2, 9, 0), ['do_not_call']],
  ]
  let n = 0
  for (const [pi, sid, plannedAt, plannedAppt, outcomes] of history) {
    // Early in the morning "today's" calls have not happened yet: move them a day back.
    const shift = plannedAt > now ? 86400_000 : 0
    const at = new Date(plannedAt.getTime() - shift)
    const appt = plannedAppt && new Date(plannedAppt.getTime() - shift)
    const p = patients[pi]
    const s = scenarios.find((x) => x.id === sid)!
    n += 1
    const t: DemoTask = {
      id: `t-${n}`, patient: { id: p.id, full_name: p.full_name }, scenario: { id: s.id, name: s.name, kind: s.kind },
      status: 'pending', appointment_at: appt?.toISOString() ?? null, scheduled_at: at.toISOString(), next_attempt_at: null,
      attempts: 0, max_attempts: 3, outcome: null, needs_staff: false, staff_reason: null, callback_wish: null, summary: null,
      last_call_id: null, resolved_at: null, created_at: new Date(at.getTime() - 3600_000).toISOString(),
      planned_outcome: outcomes[outcomes.length - 1],
    }
    state.tasks.push(t)
    outcomes.forEach((outcome, k) => {
      const start = new Date(at.getTime() + k * 2 * 3600_000)
      if (start > now) return
      t.attempts += 1
      const c: CallDetail = {
        id: `c-${n}-${k + 1}`, task_id: t.id, attempt_no: t.attempts, patient: { ...t.patient }, scenario: { ...t.scenario },
        status: 'in_progress', outcome: null, patient_verified: false, summary: null, started_at: start.toISOString(),
        answered_at: start.toISOString(), ended_at: null, duration_seconds: null, callback_wish: null, transcript: [],
      }
      state.calls.push(c)
      t.last_call_id = c.id
      applyOutcome(t, c, outcome, me.tenant.name, start)
    })
    if (t.status === 'pending') t.next_attempt_at = nextCallSlot(new Date(Math.max(now.getTime() + 3600_000, at.getTime() + 2 * 3600_000))).toISOString()
  }
  // A week of routine history, so the charts have something to show.
  const routine = ['confirmed', 'confirmed', 'no_answer', 'confirmed', 'reschedule_requested', 'confirmed', 'voicemail', 'confirmed', 'cannot_attend', 'confirmed', 'busy', 'confirmed']
  const perDay = [7, 9, 5, 11, 8, 6]
  let r = 0
  for (let d = -7; d <= -2; d++) {
    const dayStart = h(d, 0)
    if (new Intl.DateTimeFormat('en-US', { timeZone: TZ, weekday: 'short' }).format(h(d, 12)) === 'Sun') continue
    const count = perDay[(d + 7) % perDay.length]
    for (let k = 0; k < count; k++) {
      const p = patients[(k * 5 + d + 14) % 10]
      const s = scenarios[k % 3]
      const at = new Date(dayStart.getTime() + (8 * 60 + 12 + k * 53) * 60_000)
      const outcome = routine[r++ % routine.length]
      n += 1
      const t: DemoTask = {
        id: `t-${n}`, patient: { id: p.id, full_name: p.full_name }, scenario: { id: s.id, name: s.name, kind: s.kind },
        status: 'pending', appointment_at: new Date(at.getTime() + 86400_000).toISOString(), scheduled_at: at.toISOString(), next_attempt_at: null,
        attempts: 1, max_attempts: 1, outcome: null, needs_staff: false, staff_reason: null, callback_wish: null, summary: null,
        last_call_id: null, resolved_at: null, created_at: new Date(at.getTime() - 86400_000).toISOString(), planned_outcome: outcome,
      }
      const c: CallDetail = {
        id: `c-${n}-1`, task_id: t.id, attempt_no: 1, patient: { ...t.patient }, scenario: { ...t.scenario },
        status: 'in_progress', outcome: null, patient_verified: false, summary: null, started_at: at.toISOString(),
        answered_at: at.toISOString(), ended_at: null, duration_seconds: null, callback_wish: null, transcript: [],
      }
      t.last_call_id = c.id
      applyOutcome(t, c, outcome, me.tenant.name, at)
      // Old cases were handled by the team long ago.
      t.needs_staff = false
      t.resolved_at = t.staff_reason ? new Date(at.getTime() + 3 * 3600_000).toISOString() : null
      state.tasks.push(t)
      state.calls.push(c)
    }
  }
  // Upcoming tasks: reminders for tomorrow's and the day after's appointments.
  const upcoming: [number, string, Date, Date][] = [
    [0, 's-reminder', h(1, 9, 0), h(2, 10, 15)],
    [2, 's-reminder', h(1, 9, 15), h(2, 11, 45)],
    [4, 's-confirmation', h(1, 10, 0), h(6, 8, 30)],
    [8, 's-reminder', h(2, 9, 0), h(3, 14, 0)],
  ]
  for (const [pi, sid, at, appt] of upcoming) {
    const p = patients[pi]
    const s = scenarios.find((x) => x.id === sid)!
    n += 1
    state.tasks.push({
      id: `t-${n}`, patient: { id: p.id, full_name: p.full_name }, scenario: { id: s.id, name: s.name, kind: s.kind },
      status: 'pending', appointment_at: appt.toISOString(), scheduled_at: at.toISOString(), next_attempt_at: at.toISOString(),
      attempts: 0, max_attempts: 3, outcome: null, needs_staff: false, staff_reason: null, callback_wish: null, summary: null,
      last_call_id: null, resolved_at: null, created_at: now.toISOString(), planned_outcome: 'confirmed',
    })
  }
  return state
}
