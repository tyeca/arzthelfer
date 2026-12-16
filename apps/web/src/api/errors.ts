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

// German message for the UI. Server messages are shown only for validation
// errors (422/400), which the api words for the user.
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    switch (err.status) {
      case 400:
      case 409:
      case 422:
        return err.message || 'Die Eingabe ist ungültig.'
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
