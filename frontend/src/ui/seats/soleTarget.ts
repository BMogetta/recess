import type { SeatTargetOption } from './SeatTarget'

/**
 * The seat to preselect: the only one that can be picked, or null when there
 * are none or several. A card that can target its player lists the own seat
 * as an option, so with one opponent left it still asks.
 */
export function soleTarget(seats: Readonly<Record<string, SeatTargetOption>>): string | null {
  const open = Object.entries(seats).filter(([, o]) => o.available)
  return open.length === 1 ? open[0][0] : null
}
