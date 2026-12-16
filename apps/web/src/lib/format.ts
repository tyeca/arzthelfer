// Date/number formatting in German, in the practice's time zone.

let timeZone = 'Europe/Berlin'

export function setTimeZone(tz: string) {
  timeZone = tz || 'Europe/Berlin'
}

function fmt(opts: Intl.DateTimeFormatOptions) {
  return new Intl.DateTimeFormat('de-DE', { timeZone, ...opts })
}

function toDate(v: string | Date | null | undefined): Date | null {
  if (!v) return null
  const d = typeof v === 'string' ? new Date(v) : v
  return Number.isNaN(d.getTime()) ? null : d
}

// "16.12.2026, 10:30"
export function dateTime(v: string | Date | null | undefined): string {
  const d = toDate(v)
  return d ? fmt({ day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit' }).format(d) : '–'
}

// "Heute, 10:30" / "Morgen, 09:00" / "Mo., 21.12., 09:00"
export function relativeDateTime(v: string | Date | null | undefined, now = new Date()): string {
  const d = toDate(v)
  if (!d) return '–'
  const day = fmt({ year: 'numeric', month: '2-digit', day: '2-digit' })
  const time = fmt({ hour: '2-digit', minute: '2-digit' }).format(d)
  const key = day.format(d)
  if (key === day.format(now)) return `Heute, ${time}`
  if (key === day.format(new Date(now.getTime() + 86400_000))) return `Morgen, ${time}`
  if (key === day.format(new Date(now.getTime() - 86400_000))) return `Gestern, ${time}`
  return `${fmt({ weekday: 'short', day: '2-digit', month: '2-digit' }).format(d)}, ${time}`
}

export function time(v: string | Date | null | undefined): string {
  const d = toDate(v)
  return d ? fmt({ hour: '2-digit', minute: '2-digit', second: '2-digit' }).format(d) : '–'
}

export function duration(seconds: number | null | undefined): string {
  if (!seconds) return '–'
  const m = Math.floor(seconds / 60)
  const s = Math.round(seconds % 60)
  return m > 0 ? `${m}:${String(s).padStart(2, '0')} min` : `${s} s`
}

// "+493023125101" -> "+49 30 23125101", "+4915112345678" -> "+49 151 12345678".
// Only Berlin and mobile prefixes are split; other numbers keep "+49 " + rest.
export function phone(e164: string): string {
  if (!e164.startsWith('+49')) return e164
  const rest = e164.slice(3)
  if (rest.startsWith('30')) return `+49 30 ${rest.slice(2)}`
  if (rest.startsWith('1')) return `+49 ${rest.slice(0, 3)} ${rest.slice(3)}`
  return `+49 ${rest}`
}

// Value for <input type="datetime-local"> in the practice's time zone.
export function toLocalInput(d: Date): string {
  const p = Object.fromEntries(
    new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false })
      .formatToParts(d)
      .map((x) => [x.type, x.value]),
  )
  return `${p.year}-${p.month}-${p.day}T${p.hour === '24' ? '00' : p.hour}:${p.minute}`
}

// Inverse of toLocalInput: "2026-12-17T09:00" in the practice's zone -> Date.
export function fromLocalInput(v: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(v)
  if (!m) return null
  const asUtc = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5])
  // Offset of the zone at that moment (two passes handle DST edges).
  let guess = asUtc
  for (let i = 0; i < 2; i++) {
    const shown = toLocalInput(new Date(guess))
    const s = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(shown)!
    const shownUtc = Date.UTC(+s[1], +s[2] - 1, +s[3], +s[4], +s[5])
    guess += asUtc - shownUtc
  }
  return new Date(guess)
}

// "2026-12-16": the calendar day of a moment in the practice's time zone.
export function dayKey(v: string | Date): string {
  const d = typeof v === 'string' ? new Date(v) : v
  return new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
}

// Shifts a day key by n calendar days.
export function addDays(key: string, n: number): string {
  const [y, m, d] = key.split('-').map(Number)
  const t = new Date(Date.UTC(y, m - 1, d + n))
  return t.toISOString().slice(0, 10)
}

const weekdayShort = ['So', 'Mo', 'Di', 'Mi', 'Do', 'Fr', 'Sa']

// "Mo" for a day key.
export function weekdayOf(key: string): string {
  const [y, m, d] = key.split('-').map(Number)
  return weekdayShort[new Date(Date.UTC(y, m - 1, d)).getUTCDay()]
}

// "16.12." for a day key.
export function shortDay(key: string): string {
  const [, m, d] = key.split('-')
  return `${d}.${m}.`
}

export function timeShort(v: string | Date | null | undefined): string {
  const d = toDate(v)
  return d ? fmt({ hour: '2-digit', minute: '2-digit' }).format(d) : '–'
}
