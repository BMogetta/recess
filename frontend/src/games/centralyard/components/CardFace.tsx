import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from './CardFace.module.css'
import { type CardName, cardKey, GUARD, isGood, minSale } from './types'

/** Simple line glyph paths, one set per card type. */
function glyphPaths(card: CardName) {
  switch (card) {
    case 'GOOD_PHONE':
      return (
        <>
          <rect x='7' y='3' width='10' height='18' rx='2' />
          <path d='M11 18h2' />
        </>
      )
    case 'GOOD_PILLS':
      return (
        <>
          <rect x='3' y='9' width='18' height='6' rx='3' transform='rotate(-35 12 12)' />
          <path d='M10 7.5l4 9' />
        </>
      )
    case 'GOOD_SHIV':
      return (
        <>
          <path d='M14 3l2 2-7 9-2-2z' />
          <path d='M7 12l-2 2 5 5 2-2' />
          <path d='M6 18l-2 2' />
        </>
      )
    case 'GOOD_CLOTHES':
      return <path d='M8 4l-5 3 2 4 2-1v10h10V10l2 1 2-4-5-3c-1 2-2 3-4 3S9 6 8 4z' />
    case 'GOOD_TEA':
      return (
        <>
          <path d='M5 9h11v6a5 5 0 01-5 5h-1a5 5 0 01-5-5z' />
          <path d='M16 11h2a2 2 0 010 4h-2' />
          <path d='M9 3c0 2 2 2 2 4M12 3c0 2 2 2 2 4' />
        </>
      )
    case 'GOOD_CIGS':
      return (
        <>
          <rect x='3' y='13' width='15' height='4' rx='1' />
          <path d='M14 13v4M20 13v4M20 10c0-2-2-2-2-4' />
        </>
      )
    default:
      return (
        <>
          <path d='M12 3l7 3v5c0 5-3 8-7 10-4-2-7-5-7-10V6z' />
          <path d='M9 12l2 2 4-4' />
        </>
      )
  }
}

interface Props {
  card: CardName
  selected?: boolean
  /** Test id, unique per zone and position (for example cy-market-2). */
  tid?: string
}

/** Face of a Central Yard card. @package */
export function CardFace({ card, selected = false, tid }: Props) {
  const { t } = useTranslation()
  const key = cardKey(card)
  const name = t(`centralyard.cards.${key}`)
  // The stylesheet sizes the name so its longest word fits the card.
  const longestWord = Math.max(...name.split(/\s+/).map(w => w.length))
  return (
    <div
      className={styles.face}
      style={{ '--cy-name-chars': longestWord } as CSSProperties}
      data-card={key}
      data-selected={selected || undefined}
      {...(tid ? testId(tid) : {})}
    >
      <span className={styles.band} aria-hidden='true' />
      <svg
        viewBox='0 0 24 24'
        fill='none'
        stroke='currentColor'
        strokeWidth={1.6}
        strokeLinecap='round'
        strokeLinejoin='round'
        aria-hidden='true'
        className={styles.glyph}
      >
        {glyphPaths(card)}
      </svg>
      <span className={styles.name}>{name}</span>
      <span className={styles.meta} aria-hidden='true'>
        {card === GUARD
          ? t('centralyard.favorShort')
          : isGood(card) && minSale(card) > 1
            ? t('centralyard.minSale', { n: minSale(card) })
            : t('centralyard.basic')}
      </span>
    </div>
  )
}

/** Plain-text name of a card, for labels and announcements. @package */
export function useCardName() {
  const { t } = useTranslation()
  return (card: string) => t(`centralyard.cards.${cardKey(card)}`)
}
