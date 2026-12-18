import { CheckCircle2, Phone, PhoneForwarded, PhoneMissed, PhoneOff } from 'lucide-react'
import { callStatusLabels, outcomeLabel, type Tone } from '../api/labels'
import type { CallSummary } from '../api/types'

export function isRunning(c: Pick<CallSummary, 'status'>) {
  return c.status === 'dialing' || c.status === 'ringing' || c.status === 'in_progress'
}

// Label, tone and icon for a call's state or result.
export function callLook(c: Pick<CallSummary, 'status' | 'outcome'>): { label: string; tone: Tone; Icon: typeof Phone } {
  if (isRunning(c)) return { ...callStatusLabels[c.status], Icon: Phone }
  const o = outcomeLabel(c.outcome)
  const Icon = o.tone === 'ok' ? CheckCircle2 : o.tone === 'warn' ? PhoneForwarded : o.tone === 'bad' ? PhoneOff : PhoneMissed
  return { ...o, Icon }
}
