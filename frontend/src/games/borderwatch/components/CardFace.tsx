import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from './CardFace.module.css'
import { cardKind, type Faction, factionKey, orderKey, parseTroop } from './types'

/** Line glyph per faction, drawn on a 24x24 grid. */
function factionGlyph(faction: Faction) {
  switch (faction) {
    case 'CRIMSON':
      // Shield and sword.
      return (
        <>
          <path d='M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6z' />
          <path d='M12 7v9M9.5 13.5h5' />
        </>
      )
    case 'SAPPHIRE':
      // Bow and arrow.
      return (
        <>
          <path d='M7 3c6 3 6 15 0 18' />
          <path d='M7 3v18' />
          <path d='M4 12h16M17 9l3 3-3 3' />
        </>
      )
    case 'EMERALD':
      // Dagger under a hood.
      return (
        <>
          <path d='M5 12c0-5 3-8 7-8s7 3 7 8' />
          <path d='M12 8v9M10 14h4M12 17l-1 3h2z' />
        </>
      )
    case 'AMBER':
      // Lance and helm.
      return (
        <>
          <path d='M7 20v-6a5 5 0 0110 0v6z' />
          <path d='M7 16h10M12 14v2' />
          <path d='M4 20L19 3M16 3h3v3' />
        </>
      )
    case 'PURPLE':
      // Staff with a rune.
      return (
        <>
          <path d='M8 21L16 7' />
          <circle cx='17' cy='5' r='2.5' />
          <path d='M5 6l2 2-2 2M10 4l1 2.5' />
        </>
      )
    case 'SLATE':
      // Axe and hammer.
      return (
        <>
          <path d='M6 21L15 8' />
          <path d='M13 5c3-1 6 1 6 4l-4-1z' />
          <path d='M18 21L9 8M6 6l4-2 3 4-4 2z' />
        </>
      )
  }
}

/** Line glyph per order card. */
function orderGlyph(card: string) {
  switch (card) {
    case 'ORD_CHAMPION':
      return (
        <>
          <path d='M4 17l2-9 4 4 2-6 2 6 4-4 2 9z' />
          <path d='M4 20h16' />
        </>
      )
    case 'ORD_VANGUARD':
      return (
        <>
          <path d='M6 21V3' />
          <path d='M6 4h12l-3 4 3 4H6' />
        </>
      )
    case 'ORD_SQUIRE':
      return (
        <>
          <path d='M12 6l5 2v4c0 3-2 5-5 6-3-1-5-3-5-6V8z' />
          <path d='M12 9v6' />
        </>
      )
    case 'ORD_BLIZZARD':
      return (
        <>
          <path d='M12 3v18M4.2 7.5l15.6 9M4.2 16.5l15.6-9' />
          <path d='M10 4.5l2 2 2-2M10 19.5l2-2 2 2' />
        </>
      )
    case 'ORD_TRENCH':
      return (
        <>
          <path d='M3 9h4v6h10V9h4' />
          <path d='M3 19c2-1.5 4-1.5 6 0s4 1.5 6 0 4-1.5 6 0' />
        </>
      )
    case 'ORD_SCOUT':
      return (
        <>
          <path d='M2 12c3-5 7-7 10-7s7 2 10 7c-3 5-7 7-10 7s-7-2-10-7z' />
          <circle cx='12' cy='12' r='3' />
        </>
      )
    case 'ORD_REDEPLOY':
      return <path d='M4 8h14l-3-3M20 16H6l3 3' />
    case 'ORD_AMBUSH':
      return (
        <>
          <path d='M4 4l16 16M20 4L4 20' />
          <path d='M4 8V4h4M16 4h4v4M20 16v4h-4M8 20H4v-4' />
        </>
      )
    case 'ORD_DEFECTOR':
      return (
        <>
          <path d='M4 4h8v16H4z' />
          <path d='M9 12h11M17 9l3 3-3 3' />
        </>
      )
    default:
      return <circle cx='12' cy='12' r='6' />
  }
}

function Glyph({ card, className }: { card: string; className?: string }) {
  const troop = parseTroop(card)
  return (
    <svg
      viewBox='0 0 24 24'
      fill='none'
      stroke='currentColor'
      strokeWidth={1.7}
      strokeLinecap='round'
      strokeLinejoin='round'
      aria-hidden='true'
      className={className}
    >
      {troop ? factionGlyph(troop.faction) : orderGlyph(card)}
    </svg>
  )
}

/** Plain-text name of a card ("Crimson 5", "Ambush"), for labels. @package */
export function useCardName() {
  const { t } = useTranslation()
  return (card: string) => {
    const troop = parseTroop(card)
    if (troop) {
      return t('borderwatch.troopName', {
        faction: t(`borderwatch.factions.${factionKey(troop.faction)}`),
        value: troop.value,
      })
    }
    return t(`borderwatch.orders.${orderKey(card)}`)
  }
}

/** Data attributes shared by both face sizes: faction or order family. */
function faceData(card: string) {
  const troop = parseTroop(card)
  if (troop) return { 'data-faction': factionKey(troop.faction) }
  return { 'data-order': cardKind(card) }
}

interface Props {
  card: string
  selected?: boolean
  /** Test id, unique per zone and position (for example bw-hand-2). */
  tid?: string
}

/**
 * Full card face, used everywhere a card shows: hand, post sides, discard.
 * Troops and wild cards carry a corner index (value and faction or order
 * glyph) in the top-left, the part that stays visible when cards cascade on
 * a post.
 *
 * @package
 */
export function CardFace({ card, selected = false, tid }: Props) {
  const { t } = useTranslation()
  const cardName = useCardName()
  const troop = parseTroop(card)
  const kind = cardKind(card)
  const index = troop
    ? String(troop.value)
    : kind === 'wild'
      ? t(`borderwatch.wildValue.${orderKey(card)}`)
      : null
  return (
    <div
      className={styles.face}
      {...faceData(card)}
      data-selected={selected || undefined}
      data-indexed={index !== null || undefined}
      {...(tid ? testId(tid) : {})}
    >
      <span className={styles.band} aria-hidden='true' />
      {index !== null && (
        <span className={styles.index} data-long={index.length > 1 || undefined} aria-hidden='true'>
          <span className={styles.value}>{index}</span>
          <Glyph card={card} className={styles.indexGlyph} />
        </span>
      )}
      {troop ? (
        <>
          <span className={styles.srOnly}>{cardName(card)}</span>
          <Glyph card={card} className={styles.glyph} />
          <span className={styles.name} aria-hidden='true'>
            {t(`borderwatch.factions.${factionKey(troop.faction)}`)}
          </span>
          <span className={styles.meta} aria-hidden='true'>
            {t(`borderwatch.units.${factionKey(troop.faction)}`)}
          </span>
        </>
      ) : (
        <>
          {index === null && (
            <span className={styles.kind} aria-hidden='true'>
              {t(`borderwatch.kinds.${kind}`)}
            </span>
          )}
          <Glyph card={card} className={styles.glyph} />
          <span className={styles.name}>{t(`borderwatch.orders.${orderKey(card)}`)}</span>
          <span className={styles.meta} aria-hidden='true'>
            {t(`borderwatch.orderShort.${orderKey(card)}`)}
          </span>
        </>
      )}
    </div>
  )
}
