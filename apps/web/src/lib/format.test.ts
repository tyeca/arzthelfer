import { describe, expect, it } from 'vitest'
import { duration, fromLocalInput, phone, toLocalInput } from './format'

describe('format', () => {
  it('round-trips datetime-local values in Berlin time, winter and summer', () => {
    expect(toLocalInput(new Date('2026-12-16T09:00:00Z'))).toBe('2026-12-16T10:00')
    expect(fromLocalInput('2026-12-16T10:00')?.toISOString()).toBe('2026-12-16T09:00:00.000Z')
    expect(fromLocalInput('2026-07-01T10:00')?.toISOString()).toBe('2026-07-01T08:00:00.000Z')
  })

  it('formats phone numbers and durations', () => {
    expect(phone('+493023125101')).toBe('+49 30 23125101')
    expect(phone('+4915112345678')).toBe('+49 151 12345678')
    expect(duration(75)).toBe('1:15 min')
    expect(duration(9)).toBe('9 s')
    expect(duration(0)).toBe('–')
  })
})
