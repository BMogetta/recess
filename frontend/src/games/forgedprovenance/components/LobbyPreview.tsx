import type { CSSProperties } from 'react'
import { Crate } from './Crate'
import { CrateStack } from './CrateStack'
import styles from './LobbyPreview.module.css'
import { SealToken } from './SealToken'

/**
 * Lobby showcase vignette: two sealed stacks on the auction floor, a third
 * being appraised (two relics turned up, the Cursed Forgery next), and an
 * Authentication Seal. Decorative; the lobby names the game next to it.
 * @package
 */
export function ForgedProvenanceLobbyPreview({ variant = 'hero' }: { variant?: 'hero' | 'thumb' }) {
  return (
    <div className={styles.root} data-variant={variant} aria-hidden='true'>
      <div className={styles.floor}>
        <span className={styles.lot} style={{ '--i': 0 } as CSSProperties}>
          <CrateStack count={3} />
        </span>
        <span className={styles.lot} style={{ '--i': 1 } as CSSProperties}>
          <CrateStack count={1} revealed={['relic', 'relic']} />
        </span>
        {variant === 'hero' && (
          <span className={`${styles.lot} ${styles.cursed}`} style={{ '--i': 2 } as CSSProperties}>
            <Crate state='forgery' />
          </span>
        )}
      </div>
      {variant === 'hero' && (
        <div className={styles.seal}>
          <SealToken state='earned' />
          <SealToken state='empty' />
        </div>
      )}
    </div>
  )
}
