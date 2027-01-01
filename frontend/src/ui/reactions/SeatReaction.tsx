import { createContext, type ReactNode, useContext } from 'react'
import { useTranslation } from 'react-i18next'
import { SeatAnnouncement, useHasSeatAnnouncements } from '@/ui/announcements'
import { testId } from '@/utils/testId'
import { REACTION_GLYPHS, type ShownReaction } from './reactions'
import styles from './SeatReaction.module.css'

const SeatReactionsContext = createContext<ReadonlyMap<string, ShownReaction> | null>(null)

/**
 * Provides the reactions on screen, by sender id. Without a provider (replays,
 * previews of a single board) `SeatReaction` renders only its children.
 */
export const SeatReactionsProvider = SeatReactionsContext.Provider

interface Props {
  playerId: string
  /** The seat's avatar: the bubble is anchored to it. */
  children: ReactNode
}

/**
 * Wraps a seat's avatar and shows that player's latest quick reaction beside
 * it for a few seconds, over the name, without moving the layout. The bubble
 * is hidden from assistive tech: the game page announces reactions in its
 * own polite live region. Under a `SeatAnnouncements` provider it also hangs
 * the player's declarations (`SeatAnnouncement`) from the avatar.
 */
export function SeatReaction({ playerId, children }: Props) {
  const shown = useContext(SeatReactionsContext)
  const { t } = useTranslation()
  const announces = useHasSeatAnnouncements()
  if (!shown && !announces) return <>{children}</>
  const reaction = shown?.get(playerId)
  return (
    <span className={styles.anchor}>
      {children}
      {reaction && (
        <span
          key={reaction.id}
          className={styles.bubble}
          aria-hidden='true'
          data-reaction={reaction.kind}
          {...testId(`seat-reaction-${playerId}`)}
        >
          <span className={styles.glyph}>{REACTION_GLYPHS[reaction.kind]}</span>
          <span className={styles.label}>{t(`game.reactions.${reaction.kind}`)}</span>
        </span>
      )}
      <SeatAnnouncement playerId={playerId} />
    </span>
  )
}
