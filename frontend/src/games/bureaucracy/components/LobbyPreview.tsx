import type { CSSProperties } from 'react'
import { CardBack } from './CardBack'
import { DossierFace } from './DossierFace'
import styles from './LobbyPreview.module.css'
import { TrayToken } from './TrayToken'
import type { DossierType } from './types'

/** Dossiers fanned on the desk. */
const FAN: DossierType[] = ['subpoena', 'tax_audit', 'permit_freeze']

/** A tray one Subpoena away from a sanction. */
const TRAY: { type: DossierType; count: number }[] = [
  { type: 'subpoena', count: 3 },
  { type: 'noise_complaint', count: 1 },
  { type: 'asset_seizure', count: 2 },
]

/**
 * Lobby showcase vignette: dossiers fanned on a ledger, one face down being
 * slid across, and a Liability Tray one away from a sanction. Decorative;
 * the lobby names the game next to it.
 * @package
 */
export function BureaucracyLobbyPreview({ variant = 'hero' }: { variant?: 'hero' | 'thumb' }) {
  const fan = variant === 'hero' ? FAN : FAN.slice(0, 2)
  return (
    <div className={styles.root} data-variant={variant} aria-hidden='true'>
      <div className={styles.fan}>
        {fan.map((type, i) => (
          <span key={type} className={styles.card} style={{ '--i': i } as CSSProperties}>
            <DossierFace type={type} />
          </span>
        ))}
        <span className={`${styles.card} ${styles.sliding}`}>
          <CardBack />
        </span>
      </div>
      {variant === 'hero' && (
        <div className={styles.tray}>
          {TRAY.map(s => (
            <TrayToken key={s.type} type={s.type} count={s.count} />
          ))}
        </div>
      )}
    </div>
  )
}
