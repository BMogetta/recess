import type { PlayerSettingMap } from './schema-generated.zod'

/**
 * Do not disturb. The window is a daily HH:MM range in the player's time
 * zone (time_zone, or the device zone when empty or unknown); an end before
 * the start wraps past midnight, and equal ends mean no window. Notifications
 * keep arriving and are stored by the server either way: this check only
 * decides, on the client, whether one may play a sound (today, in the SFX
 * engine) or show a toast (no toast exists for incoming notifications yet;
 * the first one must check this). It
 * runs here rather than in notification-service because sound and toasts
 * only exist on the client, and the client knows the device zone.
 */

type QuietHoursSettings = Pick<
  PlayerSettingMap,
  'dnd_enabled' | 'dnd_start' | 'dnd_end' | 'time_zone'
>

const HHMM = /^([01]\d|2[0-3]):([0-5]\d)$/

function toMinutes(hhmm: string | undefined): number | null {
  const m = hhmm ? HHMM.exec(hhmm) : null
  return m ? Number(m[1]) * 60 + Number(m[2]) : null
}

/** Minutes since midnight of `date` in `timeZone` (device zone if unknown). */
export function minutesInZone(date: Date, timeZone?: string): number {
  const format = (zone: string | undefined) =>
    new Intl.DateTimeFormat('en-GB', {
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
      timeZone: zone,
    }).formatToParts(date)
  let parts: Intl.DateTimeFormatPart[]
  try {
    parts = format(timeZone || undefined)
  } catch {
    // RangeError: a zone this browser does not know. Use the device zone.
    parts = format(undefined)
  }
  const hour = Number(parts.find(p => p.type === 'hour')?.value ?? 0)
  const minute = Number(parts.find(p => p.type === 'minute')?.value ?? 0)
  return hour * 60 + minute
}

/** True while the do-not-disturb window is on. */
export function isQuietHours(s: QuietHoursSettings, now: Date = new Date()): boolean {
  if (!s.dnd_enabled) return false
  const start = toMinutes(s.dnd_start)
  const end = toMinutes(s.dnd_end)
  if (start === null || end === null || start === end) return false
  const t = minutesInZone(now, s.time_zone)
  return start < end ? t >= start && t < end : t >= start || t < end
}

/** The device's IANA time zone, or '' when the browser does not say. */
export function deviceTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone ?? ''
  } catch {
    return ''
  }
}
