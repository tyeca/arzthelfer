import type { ScenarioKind, TranscriptLine } from './types'

// Builds fictitious but realistic German conversations for the demo mode.
// No real patient data is ever used here.

export interface ConversationInput {
  kind: ScenarioKind
  patientName: string
  practiceName: string
  appointment: Date | null
  message?: string
  outcome: string
  startedAt: Date
  timeZone: string
}

export interface Conversation {
  transcript: TranscriptLine[]
  summary: string | null
  callbackWish: string | null
  patientVerified: boolean
  needsStaff: boolean
  staffReason: string | null
  durationSeconds: number
}

const weekdays = ['Sonntag', 'Montag', 'Dienstag', 'Mittwoch', 'Donnerstag', 'Freitag', 'Samstag']
const months = ['Januar', 'Februar', 'März', 'April', 'Mai', 'Juni', 'Juli', 'August', 'September', 'Oktober', 'November', 'Dezember']

export function spokenDate(d: Date, timeZone: string): string {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat('de-DE', { timeZone, weekday: 'long', day: 'numeric', month: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false })
      .formatToParts(d)
      .map((p) => [p.type, p.value]),
  )
  const wd = typeof parts.weekday === 'string' ? parts.weekday : weekdays[d.getDay()]
  const month = months[Number(parts.month) - 1] ?? ''
  return `${wd}, ${Number(parts.day)}. ${month} um ${parts.hour}:${parts.minute} Uhr`
}

export function buildConversation(c: ConversationInput): Conversation {
  const lines: [TranscriptLine['role'], string][] = []
  const a = (t: string) => lines.push(['assistant', t])
  const p = (t: string) => lines.push(['patient', t])
  const appt = c.appointment ? spokenDate(c.appointment, c.timeZone) : 'Ihrem nächsten Termin'
  let summary: string | null = null
  let callbackWish: string | null = null
  let verified = true
  let needsStaff = false
  let staffReason: string | null = null

  a(`Guten Tag, hier ist der virtuelle KI-Telefonassistent der ${c.practiceName}. Spreche ich mit ${c.patientName}?`)

  switch (c.outcome) {
    case 'wrong_person':
      p('Nein, da haben Sie sich verwählt.')
      a('Entschuldigen Sie bitte die Störung. Ich wünsche Ihnen einen schönen Tag. Auf Wiederhören.')
      verified = false
      summary = 'Angerufene Person ist nicht die Patientin bzw. der Patient. Telefonnummer prüfen.'
      needsStaff = true
      staffReason = 'Telefonnummer gehört nicht zur Person'
      break
    case 'language_barrier':
      p('Sorry… German… not good. Ich nicht verstehen.')
      a('Kein Problem. Die Praxis wird sich bei Ihnen melden. Auf Wiederhören.')
      verified = false
      summary = 'Person versteht kaum Deutsch. Rückruf durch das Team, ggf. auf Englisch.'
      needsStaff = true
      staffReason = 'Sprachbarriere'
      break
    case 'do_not_call':
      p('Ja. Bitte rufen Sie mich nicht mehr mit so einem Automaten an.')
      a('Ich habe das notiert. Sie erhalten keine weiteren Anrufe von mir. Auf Wiederhören.')
      summary = 'Möchte keine automatischen Anrufe mehr. Einwilligung wurde widerrufen.'
      break
    default:
      p('Ja, am Apparat.')
      a(intro(c, appt))
      verified = true
      switch (c.outcome) {
        case 'confirmed':
          p('Ja, der Termin passt. Ich komme.')
          a('Wunderbar, vielen Dank. Bitte bringen Sie Ihre Versichertenkarte mit. Auf Wiederhören!')
          summary = `Termin am ${appt} bestätigt.`
          break
        case 'cannot_attend':
          p('Oh, das schaffe ich leider nicht, ich bin da beruflich unterwegs.')
          a('Danke für die Rückmeldung. Ich gebe der Praxis Bescheid, dass Sie den Termin nicht wahrnehmen können. Möchten Sie einen neuen Termin?')
          p('Nein, ich melde mich selbst wieder.')
          a('In Ordnung. Ich gebe das an die Praxis weiter. Auf Wiederhören.')
          summary = 'Kann den Termin nicht wahrnehmen, meldet sich selbst für einen neuen Termin.'
          break
        case 'reschedule_requested':
          p('Hm, Dienstag ist schlecht. Geht es auch eine Woche später, am besten vormittags?')
          a('Ich selbst kann keine Termine ändern, aber ich gebe Ihren Wunsch an die Praxis weiter. Das Team ruft Sie zurück. Passt Ihnen ein Rückruf vormittags?')
          p('Ja, vormittags ist gut.')
          a('Vielen Dank, ich habe es notiert. Auf Wiederhören.')
          summary = 'Möchte den Termin verschieben, bevorzugt eine Woche später vormittags.'
          callbackWish = 'Vormittags'
          needsStaff = true
          staffReason = 'Verschiebung gewünscht'
          break
        case 'callback_requested':
          p('Ich habe noch eine Frage zu meinen Laborwerten. Kann mich jemand aus der Praxis anrufen?')
          a('Dazu kann ich leider keine Auskunft geben, aber ich sorge dafür, dass das Team Sie zurückruft. Wann erreicht man Sie am besten?')
          p('Heute ab 16 Uhr.')
          a('Danke, ich habe notiert: Rückruf heute ab 16 Uhr. Auf Wiederhören.')
          summary = 'Frage zu Laborwerten. Bittet um Rückruf durch das Team.'
          callbackWish = 'Heute ab 16 Uhr'
          needsStaff = true
          staffReason = 'Rückruf gewünscht'
          break
        case 'message_delivered':
          p('Ah, schön, danke für die Nachricht!')
          a('Sehr gern. Ich wünsche Ihnen einen schönen Tag. Auf Wiederhören.')
          summary = 'Nachricht überbracht, Person hat sich bedankt.'
          break
        default:
          p('Danke, alles klar.')
          a('Gern. Auf Wiederhören.')
          summary = 'Gespräch ohne besonderes Ergebnis.'
      }
  }

  let t = c.startedAt.getTime() + 4000
  const transcript = lines.map(([role, text]) => {
    const line = { role, text, at: new Date(t).toISOString() }
    t += 2500 + text.length * 55
    return line
  })
  return {
    transcript,
    summary,
    callbackWish,
    patientVerified: verified,
    needsStaff,
    staffReason,
    durationSeconds: Math.round((t - c.startedAt.getTime()) / 1000),
  }
}

function intro(c: ConversationInput, appt: string): string {
  switch (c.kind) {
    case 'reminder':
      return `Ich rufe an, um Sie an Ihren Termin am ${appt} zu erinnern. Passt Ihnen der Termin?`
    case 'confirmation':
      return `Ich möchte Ihren Termin am ${appt} bestätigen. Können Sie den Termin wahrnehmen?`
    case 'cancellation':
      return `Leider muss die Praxis Ihren Termin am ${appt} absagen. Möchten Sie, dass das Team Ihnen einen neuen Termin anbietet?`
    case 'callback':
      return 'Sie hatten um einen Rückruf gebeten. Worum geht es?'
    case 'message':
      return c.message ? `Ich habe eine Nachricht der Praxis für Sie: ${c.message}` : 'Ich habe eine kurze Nachricht der Praxis für Sie.'
  }
}

// Silent outcomes: nobody picked up, so there is no conversation.
export const silentOutcomes = new Set(['no_answer', 'busy', 'voicemail', 'failed'])
