import { createContext, type ReactNode, useContext, useEffect, useRef, useState } from 'react'
import { testId } from '@/utils/testId'
import {
  type Announcement,
  advanceAnnouncements,
  emptyAnnouncementQueue,
  enqueueAnnouncements,
  nextExpiry,
  type ShownAnnouncement,
} from './announcementQueue'
import styles from './SeatAnnouncements.module.css'

const SeatAnnouncementsContext = createContext<readonly ShownAnnouncement[] | null>(null)

/**
 * Keeps the game's public declarations on screen: pass every declaration
 * the current state still shows, each with a stable key. New keys are
 * queued, shown beside the speaker's seat for ten seconds, a few at a time
 * per seat, and read once by the polite live region.
 */
export function useSeatAnnouncements(items: readonly Announcement[]): readonly ShownAnnouncement[] {
  const [state, setState] = useState(emptyAnnouncementQueue)
  const initial = useRef(true)
  // Keys and wording: a new key is news, new wording (a language switch)
  // relabels what is on screen.
  const signature = items.map(a => `${a.key}\t${a.name ?? ''}\t${a.text}`).join('\n')

  // The same declarations in a new array are no news.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the signature is the identity
  useEffect(() => {
    const first = initial.current
    initial.current = false
    setState(s => advanceAnnouncements(enqueueAnnouncements(s, items, first), Date.now()))
  }, [signature])

  useEffect(() => {
    const at = nextExpiry(state)
    if (at === null) return
    const timer = window.setTimeout(
      () => setState(s => advanceAnnouncements(s, Date.now())),
      Math.max(0, at - Date.now()),
    )
    return () => window.clearTimeout(timer)
  }, [state])

  return state.shown
}

interface ProviderProps {
  items: readonly Announcement[]
  children: ReactNode
}

/**
 * Wraps a game table: shows its declarations beside the seats (through
 * `SeatReaction` and `SeatAnnouncement`) and reads each one in a polite
 * live region ("sentinel: Ping you: I guess FIREWALL").
 */
export function SeatAnnouncements({ items, children }: ProviderProps) {
  const shown = useSeatAnnouncements(items)
  // Read the lines that came on screen last (several can at once).
  const newest = Math.max(0, ...shown.map(a => a.until))
  const latest = shown.filter(a => a.until === newest)
  return (
    <SeatAnnouncementsContext.Provider value={shown}>
      {children}
      <div className={styles.srOnly} aria-live='polite' {...testId('seat-announcer')}>
        {latest.map(a => (
          <span key={a.key}>{a.name ? `${a.name}: ${a.text} ` : `${a.text} `}</span>
        ))}
      </div>
    </SeatAnnouncementsContext.Provider>
  )
}

/** Whether a `SeatAnnouncements` provider is above. */
export function useHasSeatAnnouncements(): boolean {
  return useContext(SeatAnnouncementsContext) !== null
}

interface BubbleProps {
  playerId: string
  /**
   * For a seat that draws no avatar (the own seat in most games): brings its
   * own zero-height anchor, so the bubbles hang from wherever it is placed.
   */
  standalone?: boolean
}

/**
 * The declarations of one player, as speech bubbles beside their seat. Put
 * it inside a positioned element next to the seat's avatar or name (
 * `SeatReaction` already renders one for the avatar it wraps). It opens
 * toward the felt: down from the far seats, up from the own seat. Hidden
 * from assistive tech: the provider's live region reads each line.
 */
export function SeatAnnouncement({ playerId, standalone = false }: BubbleProps) {
  const shown = useContext(SeatAnnouncementsContext)
  const lines = shown?.filter(a => a.playerId === playerId) ?? []
  if (lines.length === 0) return null
  if (standalone) {
    return (
      <span className={styles.anchor}>
        <SeatAnnouncement playerId={playerId} />
      </span>
    )
  }
  return (
    <span className={styles.stack} aria-hidden='true' {...testId(`seat-announcement-${playerId}`)}>
      {lines.map(a => (
        <span key={a.key} className={styles.bubble}>
          {a.text}
        </span>
      ))}
    </span>
  )
}
