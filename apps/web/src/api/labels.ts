import type { CallConsent, CallStatus, ScenarioKind, TaskStatus } from './types'

// German UI labels for API enums. Unknown values are shown as they are, so a
// new outcome from the api never breaks the panel.

export type Tone = 'ok' | 'warn' | 'bad' | 'info' | 'neutral'

export const outcomeLabels: Record<string, { label: string; tone: Tone }> = {
  confirmed: { label: 'Termin bestätigt', tone: 'ok' },
  cannot_attend: { label: 'Kann nicht kommen', tone: 'warn' },
  reschedule_requested: { label: 'Möchte verschieben', tone: 'warn' },
  callback_requested: { label: 'Rückruf gewünscht', tone: 'warn' },
  needs_staff: { label: 'Team muss übernehmen', tone: 'warn' },
  wrong_person: { label: 'Falsche Person', tone: 'bad' },
  voicemail: { label: 'Mailbox', tone: 'neutral' },
  other: { label: 'Sonstiges', tone: 'neutral' },
  message_delivered: { label: 'Nachricht überbracht', tone: 'ok' },
  language_barrier: { label: 'Sprachbarriere', tone: 'warn' },
  do_not_call: { label: 'Keine Anrufe mehr', tone: 'bad' },
  no_answer: { label: 'Nicht erreicht', tone: 'neutral' },
  busy: { label: 'Besetzt', tone: 'neutral' },
  failed: { label: 'Technischer Fehler', tone: 'bad' },
  no_result: { label: 'Ohne Ergebnis', tone: 'neutral' },
}

export function outcomeLabel(outcome: string | null | undefined): { label: string; tone: Tone } {
  if (!outcome) return { label: '–', tone: 'neutral' }
  return outcomeLabels[outcome] ?? { label: outcome, tone: 'neutral' }
}

export const taskStatusLabels: Record<TaskStatus, { label: string; tone: Tone }> = {
  pending: { label: 'Geplant', tone: 'info' },
  queued: { label: 'In Warteschlange', tone: 'info' },
  in_progress: { label: 'Läuft', tone: 'info' },
  completed: { label: 'Abgeschlossen', tone: 'ok' },
  failed: { label: 'Fehlgeschlagen', tone: 'bad' },
  cancelled: { label: 'Abgebrochen', tone: 'neutral' },
}

export const callStatusLabels: Record<CallStatus, { label: string; tone: Tone }> = {
  dialing: { label: 'Wählt', tone: 'info' },
  ringing: { label: 'Klingelt', tone: 'info' },
  in_progress: { label: 'Im Gespräch', tone: 'info' },
  completed: { label: 'Beendet', tone: 'ok' },
  no_answer: { label: 'Nicht erreicht', tone: 'neutral' },
  busy: { label: 'Besetzt', tone: 'neutral' },
  failed: { label: 'Fehler', tone: 'bad' },
}

export const scenarioKindLabels: Record<ScenarioKind, string> = {
  reminder: 'Terminerinnerung',
  confirmation: 'Terminbestätigung',
  cancellation: 'Absage / Verschiebung',
  callback: 'Rückruf',
  message: 'Persönliche Nachricht',
}

export const consentLabels: Record<CallConsent, { label: string; tone: Tone }> = {
  granted: { label: 'Einwilligung erteilt', tone: 'ok' },
  unknown: { label: 'Nicht erfragt', tone: 'warn' },
  revoked: { label: 'Widerrufen', tone: 'bad' },
}

export const languageLabels: Record<string, string> = {
  de: 'Deutsch',
  en: 'Englisch',
  tr: 'Türkisch',
  ru: 'Russisch',
  ar: 'Arabisch',
  pl: 'Polnisch',
  uk: 'Ukrainisch',
}
