import { describe, expect, it } from 'vitest'
import { isQuietHours, minutesInZone } from '../quietHours'

// 2026-07-01 12:30 UTC: 09:30 in Buenos Aires (UTC-3), 21:30 in Tokyo (UTC+9).
const NOON_UTC = new Date('2026-07-01T12:30:00Z')

describe('minutesInZone', () => {
  it('reads the wall clock of the given zone', () => {
    expect(minutesInZone(NOON_UTC, 'UTC')).toBe(12 * 60 + 30)
    expect(minutesInZone(NOON_UTC, 'America/Argentina/Buenos_Aires')).toBe(9 * 60 + 30)
    expect(minutesInZone(NOON_UTC, 'Asia/Tokyo')).toBe(21 * 60 + 30)
  })

  it('falls back to the device zone for a zone the browser does not know', () => {
    expect(minutesInZone(NOON_UTC, 'Mars/Olympus_Mons')).toBe(minutesInZone(NOON_UTC, undefined))
  })
})

describe('isQuietHours', () => {
  const base = { dnd_enabled: true, time_zone: 'UTC' }

  it('is off unless enabled', () => {
    expect(
      isQuietHours({ ...base, dnd_enabled: false, dnd_start: '00:00', dnd_end: '23:59' }, NOON_UTC),
    ).toBe(false)
  })

  it('covers a same-day window, start inclusive and end exclusive', () => {
    const s = { ...base, dnd_start: '12:30', dnd_end: '13:00' }
    expect(isQuietHours(s, NOON_UTC)).toBe(true)
    expect(isQuietHours({ ...s, dnd_start: '12:00', dnd_end: '12:30' }, NOON_UTC)).toBe(false)
  })

  it('wraps past midnight when the end is before the start', () => {
    const night = { ...base, dnd_start: '22:00', dnd_end: '08:00' }
    expect(isQuietHours(night, new Date('2026-07-01T23:15:00Z'))).toBe(true)
    expect(isQuietHours(night, new Date('2026-07-01T03:00:00Z'))).toBe(true)
    expect(isQuietHours(night, NOON_UTC)).toBe(false)
  })

  it("evaluates the window in the player's time zone", () => {
    // 21:30 in Tokyo is inside a 21:00-07:00 window there, while it is
    // midday in UTC.
    const s = { dnd_enabled: true, dnd_start: '21:00', dnd_end: '07:00' }
    expect(isQuietHours({ ...s, time_zone: 'Asia/Tokyo' }, NOON_UTC)).toBe(true)
    expect(isQuietHours({ ...s, time_zone: 'UTC' }, NOON_UTC)).toBe(false)
  })

  it('treats equal or malformed ends as no window', () => {
    expect(isQuietHours({ ...base, dnd_start: '12:00', dnd_end: '12:00' }, NOON_UTC)).toBe(false)
    expect(isQuietHours({ ...base, dnd_start: '25:00', dnd_end: '13:00' }, NOON_UTC)).toBe(false)
  })
})
