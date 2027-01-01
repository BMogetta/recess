/**
 * A public declaration a player makes out loud at the table (a Ping guess,
 * a declared dossier type, a bid). `key` identifies it across state updates,
 * so the same declaration seen again is not announced twice.
 */
export interface Announcement {
  key: string
  /** Who said it: the bubble sits beside this player's seat. */
  playerId: string
  /** What they said, as a short chat line. */
  text: string
  /** The speaker's name, for the screen reader line ("sentinel: ..."). */
  name?: string
}

export interface ShownAnnouncement extends Announcement {
  /** When it leaves the seat, in ms since the epoch. */
  until: number
}

export interface AnnouncementQueue {
  seen: ReadonlySet<string>
  /** Announcements waiting for room beside their seat, oldest first. */
  waiting: readonly Announcement[]
  /** Announcements on screen, oldest first. */
  shown: readonly ShownAnnouncement[]
}

/** How long a declaration stays beside its seat. */
export const ANNOUNCE_SHOW_MS = 10_000

/** Lines shown at once beside one seat; more wait their turn. */
export const ANNOUNCE_MAX_PER_SEAT = 2

export function emptyAnnouncementQueue(): AnnouncementQueue {
  return { seen: new Set(), waiting: [], shown: [] }
}

/**
 * Queues every item whose key was not seen before, in the given order. On
 * the first call (`initial`) only the newest unseen item is queued: a page
 * opened mid-game repeats the latest declaration, not the whole history.
 */
export function enqueueAnnouncements(
  state: AnnouncementQueue,
  items: readonly Announcement[],
  initial = false,
): AnnouncementQueue {
  state = relabel(state, items)
  const fresh = items.filter(a => !state.seen.has(a.key))
  if (fresh.length === 0) return state
  const seen = new Set(state.seen)
  for (const a of fresh) seen.add(a.key)
  const queued = initial ? fresh.slice(-1) : fresh
  return { seen, waiting: [...state.waiting, ...queued], shown: state.shown }
}

/**
 * Takes the wording of lines already queued from `items` with the same key,
 * so a language switch reaches the lines on screen too.
 */
function relabel(state: AnnouncementQueue, items: readonly Announcement[]): AnnouncementQueue {
  const byKey = new Map(items.map(a => [a.key, a]))
  let changed = false
  const update = <T extends Announcement>(a: T): T => {
    const next = byKey.get(a.key)
    if (!next || (next.text === a.text && next.name === a.name)) return a
    changed = true
    return { ...a, text: next.text, name: next.name }
  }
  const shown = state.shown.map(update)
  const waiting = state.waiting.map(update)
  return changed ? { seen: state.seen, waiting, shown } : state
}

/**
 * Drops what has expired by `now` and moves waiting announcements on screen
 * while their seat has room. A waiting line never jumps ahead of an older
 * one for the same seat.
 */
export function advanceAnnouncements(state: AnnouncementQueue, now: number): AnnouncementQueue {
  const shown: ShownAnnouncement[] = state.shown.filter(a => a.until > now)
  const waiting: Announcement[] = []
  const blocked = new Set<string>()
  for (const a of state.waiting) {
    const onSeat = shown.filter(s => s.playerId === a.playerId).length
    if (!blocked.has(a.playerId) && onSeat < ANNOUNCE_MAX_PER_SEAT) {
      shown.push({ ...a, until: now + ANNOUNCE_SHOW_MS })
    } else {
      blocked.add(a.playerId)
      waiting.push(a)
    }
  }
  if (shown.length === state.shown.length && waiting.length === state.waiting.length) return state
  return { seen: state.seen, waiting, shown }
}

/** When the screen next changes on its own (an expiry), or null. */
export function nextExpiry(state: AnnouncementQueue): number | null {
  if (state.shown.length === 0) return null
  return Math.min(...state.shown.map(a => a.until))
}
