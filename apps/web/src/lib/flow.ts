import { outcomeLabel } from '../api/labels'
import type { Scenario } from '../api/types'

// Builds the visual call flow of a scenario from its definition. The flow is
// a fixed skeleton (greeting, identity check, the scenario's task) plus one
// branch per group of outcomes the scenario allows.

export type NodeKind = 'start' | 'step' | 'check' | 'ok' | 'team' | 'end'

export interface FlowNode {
  id: string
  kind: NodeKind
  title: string
  desc: string
  compact?: boolean
  edgeLabel?: string // label on the edge from the parent
  children: FlowNode[]
  purpose: string
  items?: string[]
  outcomes?: string[]
  meta?: string[]
}

const scenarioTitles: Record<Scenario['kind'], string> = {
  reminder: 'An Termin erinnern',
  confirmation: 'Termin bestätigen',
  cancellation: 'Absage mitteilen',
  callback: 'Rückrufbitte ausrichten',
  message: 'Nachricht überbringen',
}

function fill(text: string, practice: string) {
  return text.replaceAll('{praxis}', practice).replaceAll('{name}', 'Frau/Herrn …')
}

export function retryText(minutes: number[] | undefined): string {
  if (!minutes || minutes.length === 0) return 'keine Wiederholung'
  return minutes.map((m) => (m >= 60 && m % 60 === 0 ? `${m / 60} h` : `${m} min`)).join(', ')
}

export function buildFlow(s: Scenario, practice: string): FlowNode {
  const d = s.definition
  const allowed = new Set(d.allowed_outcomes)
  const retry = retryText(d.settings?.retry_minutes)

  const branches: FlowNode[] = []
  const okOutcomes = ['confirmed', 'message_delivered'].filter((o) => allowed.has(o))
  if (okOutcomes.length > 0 || s.kind === 'callback') {
    branches.push({
      id: 'ok',
      kind: 'ok',
      title: 'Ergebnis speichern',
      desc: okOutcomes.map((o) => outcomeLabel(o).label).join(', ') || 'Rückrufzeit notiert',
      edgeLabel: 'Erledigt',
      purpose: 'Der Assistent speichert das Ergebnis und eine kurze Zusammenfassung. Die Praxis sieht es sofort im Dashboard. Termine ändert der Assistent nie selbst.',
      outcomes: okOutcomes,
      children: [
        {
          id: 'end-ok',
          kind: 'end',
          compact: true,
          title: 'Verabschieden',
          desc: '',
          purpose: 'Kurze, freundliche Verabschiedung. Das Gespräch endet.',
          children: [],
        },
      ],
    })
  }
  const teamOutcomes = ['cannot_attend', 'reschedule_requested', 'callback_requested', 'needs_staff', 'other'].filter((o) => allowed.has(o))
  if (teamOutcomes.length > 0) {
    branches.push({
      id: 'team',
      kind: 'team',
      title: 'Übergabe an das Team',
      desc: d.handoff,
      edgeLabel: 'Wunsch / Frage',
      purpose: d.handoff,
      outcomes: teamOutcomes,
      meta: [`${teamOutcomes.length} Ergebnisse`],
      children: [],
    })
  }
  if (allowed.has('language_barrier')) {
    branches.push({
      id: 'lang',
      kind: 'team',
      title: 'Sprachbarriere',
      desc: 'Höflich beenden, das Team ruft persönlich zurück.',
      edgeLabel: 'Versteht kein Deutsch',
      purpose: 'Versteht die Person kaum Deutsch, beendet der Assistent das Gespräch höflich. Der Fall erscheint bei „Für das Team“, damit jemand persönlich zurückruft.',
      outcomes: ['language_barrier'],
      children: [],
    })
  }
  if (allowed.has('do_not_call')) {
    branches.push({
      id: 'dnc',
      kind: 'end',
      title: 'Keine Anrufe mehr',
      desc: 'Einwilligung wird sofort widerrufen.',
      edgeLabel: 'Möchte keine Anrufe',
      purpose: 'Bittet die Person, nicht mehr angerufen zu werden, bestätigt der Assistent das und beendet das Gespräch. Die Einwilligung wird automatisch widerrufen, weitere Anrufe sind gesperrt.',
      outcomes: ['do_not_call'],
      children: [],
    })
  }

  const task: FlowNode = {
    id: 'task',
    kind: 'step',
    title: scenarioTitles[s.kind] ?? s.name,
    desc: d.goal,
    edgeLabel: 'Identität bestätigt',
    purpose: d.goal,
    items: d.questions,
    meta: [`${d.questions.length} ${d.questions.length === 1 ? 'Frage' : 'Fragen'}`, `${d.allowed_outcomes.length} Ergebnisse`],
    children: branches,
  }

  const identityChildren: FlowNode[] = []
  if (allowed.has('wrong_person')) {
    identityChildren.push({
      id: 'wrong',
      kind: 'end',
      compact: true,
      title: 'Falsche Person',
      desc: '',
      edgeLabel: 'Andere Person',
      purpose: 'Meldet sich jemand anderes, entschuldigt sich der Assistent und beendet das Gespräch, ohne Details zu nennen. Das Team prüft die Telefonnummer.',
      outcomes: ['wrong_person'],
      children: [],
    })
  }
  identityChildren.push(task)
  if (allowed.has('voicemail')) {
    identityChildren.push({
      id: 'voicemail',
      kind: 'check',
      compact: true,
      title: 'Mailbox',
      desc: '',
      edgeLabel: 'Ansage',
      purpose: `Der Assistent hinterlässt keine Nachricht auf der Mailbox (Datenschutz). Neuer Versuch nach ${retry}.`,
      outcomes: ['voicemail'],
      children: [],
    })
  }

  return {
    id: 'start',
    kind: 'start',
    title: 'Anruf startet',
    desc: '',
    purpose: 'Der Anruf startet zur geplanten Zeit, nur innerhalb der Anrufzeiten der Praxis und nur bei erteilter Einwilligung.',
    children: [
      {
        id: 'greet',
        kind: 'step',
        title: 'Begrüßung',
        desc: fill(d.greeting, practice),
        purpose: `Der Assistent stellt sich als KI vor (EU AI Act, Art. 50) und fragt nach der Person.\n\n„${fill(d.greeting, practice)}“`,
        meta: ['KI-Hinweis'],
        children: [
          {
            id: 'identity',
            kind: 'check',
            title: 'Identität prüfen',
            desc: 'Details erst nach Bestätigung der Person.',
            purpose: 'Termindetails oder Nachrichten nennt der Assistent erst, wenn die Person bestätigt hat, dass sie die richtige ist (§ 203 StGB, DSGVO).',
            children: identityChildren,
          },
        ],
      },
    ],
  }
}

// --- layout -------------------------------------------------------------------

export interface Placed {
  node: FlowNode
  x: number
  y: number
  w: number
  h: number
  parent?: Placed
}

const GAP_X = 20
const ROW = 64 // vertical gap between rows

export function size(n: FlowNode): { w: number; h: number } {
  if (n.kind === 'start') return { w: 180, h: 42 }
  if (n.compact) return { w: 180, h: 58 }
  return { w: 224, h: 124 }
}

// Tidy top-down tree: each subtree gets the width of its children side by side.
export function layout(root: FlowNode): { placed: Placed[]; width: number; height: number } {
  const widths = new Map<FlowNode, number>()
  const measure = (n: FlowNode): number => {
    const own = size(n).w
    const kids = n.children.reduce((s, c) => s + measure(c), 0) + Math.max(0, n.children.length - 1) * GAP_X
    const w = Math.max(own, kids)
    widths.set(n, w)
    return w
  }
  measure(root)

  const rowHeights: number[] = []
  const depthOf = (n: FlowNode, d: number) => {
    rowHeights[d] = Math.max(rowHeights[d] ?? 0, size(n).h)
    n.children.forEach((c) => depthOf(c, d + 1))
  }
  depthOf(root, 0)
  const rowY: number[] = []
  rowHeights.reduce((y, h, i) => {
    rowY[i] = y
    return y + h + ROW
  }, 24)

  const placed: Placed[] = []
  const place = (n: FlowNode, left: number, depth: number, parent?: Placed) => {
    const total = widths.get(n) ?? 0
    const { w, h } = size(n)
    const p: Placed = { node: n, x: left + (total - w) / 2, y: rowY[depth], w, h, parent }
    placed.push(p)
    const kidsWidth = n.children.reduce((s, c) => s + (widths.get(c) ?? 0), 0) + Math.max(0, n.children.length - 1) * GAP_X
    let x = left + (total - kidsWidth) / 2
    for (const c of n.children) {
      place(c, x, depth + 1, p)
      x += (widths.get(c) ?? 0) + GAP_X
    }
  }
  place(root, 24, 0)
  const width = (widths.get(root) ?? 0) + 48
  const last = rowHeights.length - 1
  const height = rowY[last] + rowHeights[last] + 32
  return { placed, width, height }
}
