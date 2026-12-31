import type { CSSProperties } from 'react'
import { CardDisplay, type CardName } from './CardDisplay'
import styles from './LobbyPreview.module.css'
import { tokensToWinFor } from './tokens'

const HERO_HAND: CardName[] = ['ping', 'root', 'firewall']
const TOKENS_TO_WIN = tokensToWinFor(2)
const TOKENS_HELD = 3

function fanPose(i: number, count: number): CSSProperties {
  const pos = i - (count - 1) / 2
  return { '--pos': pos, '--lift': Math.abs(pos) } as CSSProperties
}

/**
 * Lobby showcase vignette: a hand of processes fanned over a terminal desk,
 * with the access tokens still to win. Decorative; the lobby names the game
 * next to it.
 * @package
 */
export function RootAccessLobbyPreview({ variant = 'hero' }: { variant?: 'hero' | 'thumb' }) {
  const hand: CardName[] = variant === 'hero' ? HERO_HAND : ['root']
  return (
    <div className={styles.root} data-variant={variant} aria-hidden='true'>
      <div className={styles.hand}>
        {hand.map((card, i) => (
          <div
            key={card}
            className={styles.slot}
            style={fanPose(i, hand.length)}
            data-center={i === Math.floor(hand.length / 2) || undefined}
          >
            <CardDisplay card={card} />
          </div>
        ))}
      </div>
      {variant === 'hero' && (
        <div className={styles.tokens}>
          {Array.from({ length: TOKENS_TO_WIN }, (_, i) => (
            <span
              // biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional
              key={i}
              className={styles.token}
              data-filled={i < TOKENS_HELD || undefined}
            />
          ))}
        </div>
      )}
    </div>
  )
}
