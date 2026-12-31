import type { CSSProperties } from 'react'
import { Card } from '@/ui/cards'
import { CardFace } from './CardFace'
import styles from './LobbyPreview.module.css'
import type { PostView } from './postView'
import { Watchtower } from './Watchtower'

/** Your color run under the center post, and the rival's start above it. */
const NEAR = ['CRIMSON_7', 'CRIMSON_8', 'CRIMSON_9']
const FAR = ['SAPPHIRE_5', 'SAPPHIRE_6']
const POSTS = [4, 5, 6]

/** Post n as the vignette shows it: the center one secured by you. */
function vignettePost(n: number): PostView {
  const secured = n === 5
  return {
    n,
    control: secured ? 'self' : 'contested',
    claim: null,
    occupied: secured,
    blizzard: false,
    trench: false,
  }
}

/**
 * Lobby showcase vignette: three posts on the frontier, the center one
 * secured by a color run. Decorative; the lobby names the game next to it.
 * @package
 */
export function BorderwatchLobbyPreview({ variant = 'hero' }: { variant?: 'hero' | 'thumb' }) {
  if (variant === 'thumb') {
    return (
      <div className={styles.root} data-variant='thumb' aria-hidden='true'>
        <div className={styles.thumbCard}>
          <Card front={<CardFace card='CRIMSON_9' />} hoverLift={false} />
        </div>
        <span className={styles.marker} data-owner='self'>
          <Watchtower view={vignettePost(5)} />
        </span>
      </div>
    )
  }
  return (
    <div className={styles.root} data-variant='hero' aria-hidden='true'>
      <div className={styles.far}>
        {FAR.map(card => (
          <span key={card} className={styles.mini}>
            <CardFace card={card} />
          </span>
        ))}
      </div>
      <div className={styles.frontier}>
        {POSTS.map(n => (
          <span key={n} className={styles.marker} data-owner={n === 5 ? 'self' : undefined}>
            <Watchtower view={vignettePost(n)} />
          </span>
        ))}
      </div>
      <div className={styles.near}>
        {NEAR.map((card, i) => (
          <div key={card} className={styles.slot} style={{ '--i': i } as CSSProperties}>
            <Card front={<CardFace card={card} />} hoverLift={false} />
          </div>
        ))}
      </div>
    </div>
  )
}
