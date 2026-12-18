export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401
}

// German texts for the api's error codes. The api's own messages are English
// developer texts, so the panel never shows them.
const codeMessages: Record<string, string> = {
  invalid_credentials: 'E-Mail oder Passwort ist falsch.',
  rate_limited: 'Zu viele Versuche. Bitte warten Sie einen Moment.',
  duplicate_phone: 'Diese Telefonnummer ist bereits einer Person zugeordnet.',
  invalid_phone: 'Bitte geben Sie eine deutsche Telefonnummer an, z. B. 030 23125 123 oder +49 30 23125123.',
  invalid_name: 'Bitte geben Sie den Namen an (höchstens 200 Zeichen).',
  invalid_patient: 'Bitte geben Sie Name und Telefonnummer an.',
  invalid_language: 'Unbekannte Sprache.',
  invalid_consent: 'Ungültige Angabe zur Einwilligung.',
  invalid_consent_source: 'Bitte wählen Sie, wie die Einwilligung erteilt wurde.',
  invalid_external_ref: 'Die Patientennummer ist zu lang.',
  no_consent: 'Ohne Einwilligung der Person darf nicht angerufen werden.',
  invalid_appointment_at: 'Bitte geben Sie einen Termin in der Zukunft an.',
  appointment_required: 'Bitte geben Sie den Termin an.',
  invalid_message: 'Bitte geben Sie die Nachricht ein (höchstens 500 Zeichen).',
  message_required: 'Bitte geben Sie die Nachricht ein.',
  invalid_scheduled_at: 'Der Anruf kann höchstens ein Jahr im Voraus geplant werden.',
  invalid_time: 'Ungültiger Zeitpunkt.',
  invalid_max_attempts: 'Die Anzahl der Versuche muss zwischen 1 und 10 liegen.',
  invalid_retry_minutes: 'Ungültige Wiederholungsabstände.',
  script_needs_ai_notice: 'Die Begrüßung muss sagen, dass ein KI-Assistent anruft (EU AI Act).',
  invalid_script: 'Der Gesprächstext ist zu lang oder an dieser Stelle nicht erlaubt.',
  invalid_script_placeholder: 'Unbekannter Platzhalter. Erlaubt sind {praxis}, {patient} und im Anliegen {termin}.',
  invalid_task: 'Bitte wählen Sie Person und Szenario.',
  unknown_patient: 'Diese Person gibt es nicht mehr.',
  unknown_scenario: 'Dieses Szenario gibt es nicht mehr.',
  invalid_scenario: 'Bitte wählen Sie ein Szenario.',
  scenario_inactive: 'Dieses Szenario ist deaktiviert.',
  task_finished: 'Diese Aufgabe ist bereits abgeschlossen.',
  not_cancellable: 'Nur geplante Aufgaben können abgebrochen werden.',
  duplicate: 'Diese Aufgabe wurde bereits angelegt.',
  outside_call_window: 'Der Zeitpunkt liegt außerhalb der Anrufzeiten der Praxis.',
}

// German message for the UI.
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    const known = codeMessages[err.code]
    if (known) return known
    switch (err.status) {
      case 400:
      case 409:
      case 422:
        return 'Die Eingabe ist ungültig. Bitte prüfen Sie die Angaben.'
      case 401:
        return 'Bitte melden Sie sich an.'
      case 403:
        return 'Dafür fehlen Ihnen die Berechtigungen.'
      case 404:
        return 'Nicht gefunden.'
      case 429:
        return 'Zu viele Anfragen. Bitte warten Sie einen Moment.'
      default:
        return 'Der Server ist gerade nicht erreichbar. Bitte versuchen Sie es später erneut.'
    }
  }
  return 'Verbindung fehlgeschlagen. Bitte prüfen Sie Ihre Internetverbindung.'
}
