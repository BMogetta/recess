import { Fragment } from 'react'
import type { CardName } from './CardDisplay'
import { CARD_META } from './CardDisplay'
import styles from './CardDisplay.module.css'

interface Props {
  card: CardName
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
export function CardFace({ card }: Props) {
  const meta = CARD_META[card]

  return (
    <div className={styles.cardFace} data-card={card}>
      <div className={styles.header}>
        <span className={styles.value}>{meta.value}</span>
        <span className={styles.name}>{breakable(meta.label)}</span>
      </div>
      <span className={styles.rule} aria-hidden='true' />
      <div className={styles.effect}>{meta.effect}</div>
      <div className={styles.footer}>
        <span className={styles.valueLarge}>{meta.value}</span>
      </div>
    </div>
  )
}
