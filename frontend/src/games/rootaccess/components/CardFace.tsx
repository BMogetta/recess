import { Fragment } from 'react'
import { useTranslation } from 'react-i18next'
import { FitText } from '@/ui/cards'
import type { CardName } from './CardDisplay'
import { CARD_EFFECT_KEYS, CARD_META } from './CardDisplay'
import styles from './CardDisplay.module.css'
import { CardEmblem } from './CardEmblem'

interface Props {
  card: CardName
  /** Thumbnail variant: no rules text, the emblem takes the space. Every
   * other face shows the full rules text, shrunk to fit if needed. */
  compact?: boolean
}

type Tier = 'low' | 'mid' | 'high' | 'apex'

/** Restrained rank tiers: 0-2, 3-5, 6-8, and the top card. */
function tierOf(value: number): Tier {
  if (value >= 9) return 'apex'
  if (value >= 6) return 'high'
  if (value >= 3) return 'mid'
  return 'low'
}

const PATTERN: Record<CardName, 'circuit' | 'hex' | 'scan' | 'rings' | 'grid'> = {
  backdoor: 'grid',
  ping: 'rings',
  sniffer: 'scan',
  buffer_overflow: 'scan',
  firewall: 'hex',
  reboot: 'rings',
  debugger: 'circuit',
  swap: 'circuit',
  encrypted_key: 'hex',
  root: 'circuit',
}

/**
 * Long names like BUFFER_OVERFLOW may wrap only after an underscore: the
 * <wbr> is the sole break opportunity, and the name's CSS forbids emergency
 * breaks inside a word.
 */
function breakable(label: string) {
  const parts = label.split('_')
  return parts.map((part, i) => (
    // biome-ignore lint/suspicious/noArrayIndexKey: label segments are static and positional
    <Fragment key={i}>
      {part}
      {i < parts.length - 1 && (
        <>
          _<wbr />
        </>
      )}
    </Fragment>
  ))
}

/** @package */
export function CardFace({ card, compact = false }: Props) {
  const { t } = useTranslation()
  const meta = CARD_META[card]

  return (
    <div
      className={styles.cardFace}
      data-card={card}
      data-tier={tierOf(meta.value)}
      data-compact={compact || undefined}
      data-card-face=''
    >
      {/* The {' '} separators do not render (flex containers drop whitespace)
          but keep the words apart in the text of a card button. */}
      <div className={styles.header}>
        <FitText className={styles.value}>{meta.value}</FitText>{' '}
        <FitText className={styles.name}>{breakable(meta.label)}</FitText>
      </div>{' '}
      {!compact && (
        <FitText as='div' className={styles.effect}>
          {t(CARD_EFFECT_KEYS[card])}
        </FitText>
      )}{' '}
      <div className={styles.footer}>
        <span className={styles.valueLarge}>{meta.value}</span>
      </div>
      {/* Last in the DOM, shown second (CSS order): a card button is named by
          its face text, and the emblem's name must not split the printed text. */}
      <div className={styles.art} data-pattern={PATTERN[card]}>
        <span className={styles.sheen} aria-hidden='true' />
        <div className={styles.emblemBox}>
          <CardEmblem card={card} />
        </div>
      </div>
    </div>
  )
}
