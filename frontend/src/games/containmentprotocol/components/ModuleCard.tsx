import { testId } from '@/utils/testId'
import { colorLetter } from './logic'
import styles from './ModuleCard.module.css'
import type { HandCard } from './types'

interface Props {
  /** Color and value; an empty color means the card is face-down to the viewer. */
  color: string
  value: number
  /** Clue knowledge to show under the card (hand cards only). */
  knowledge?: HandCard['knowledge']
  /** Colors in play, for the knowledge pips. */
  colors?: string[]
  /** Accessible name of the card. */
  label: string
  /** The clue being composed would point at this card. */
  highlighted?: boolean
  selected?: boolean
  size?: 'sm' | 'md'
  /** False when the clue pips render elsewhere (under a kit table card). */
  showKnowledge?: boolean
  onClick?: () => void
  disabled?: boolean
  testIdValue?: string
}

/**
 * One module card. Face-up it shows its cable color (tint plus letter, so
 * color is never the only cue) and value; face-down it shows what clues say
 * about it. Interactive cards are buttons; others are images.
 * @package
 */
export function ModuleCard({
  color,
  value,
  knowledge,
  colors = [],
  label,
  highlighted = false,
  selected = false,
  size = 'md',
  showKnowledge = true,
  onClick,
  disabled = false,
  testIdValue,
}: Props) {
  const faceUp = color !== '' && value > 0
  const body = (
    <>
      <span className={styles.card} data-color={faceUp ? color : undefined} data-facedown={!faceUp}>
        {faceUp ? (
          <>
            <span className={styles.corner} aria-hidden='true'>
              {colorLetter(color)}
            </span>
            <span className={styles.value} aria-hidden='true'>
              {value}
            </span>
          </>
        ) : (
          <span className={styles.back} aria-hidden='true'>
            <span className={styles.backClues}>
              {knowledge?.color_clues.map(c => (
                <span key={c} className={styles.backPip} data-color={c}>
                  {colorLetter(c)}
                </span>
              ))}
            </span>
            <span className={styles.backValue}>
              {knowledge?.value_clue ? knowledge.value_clue : '?'}
            </span>
          </span>
        )}
      </span>
      {knowledge && showKnowledge && <ModuleKnowledge knowledge={knowledge} colors={colors} />}
    </>
  )
  const common = {
    className: styles.slot,
    'data-size': size,
    'data-highlighted': highlighted,
    'data-selected': selected,
    'data-touched': knowledge?.touched ?? false,
    ...(testIdValue ? testId(testIdValue) : {}),
  }
  if (onClick) {
    return (
      <button
        type='button'
        {...common}
        aria-label={label}
        aria-pressed={selected}
        disabled={disabled}
        onClick={onClick}
      >
        {body}
      </button>
    )
  }
  return (
    <span {...common} role='img' aria-label={label}>
      {body}
    </span>
  )
}

/**
 * What clues say about a hand card: possible colors as pips, possible values
 * as digits. Decorative; the card's accessible name carries the same facts.
 * @package
 */
export function ModuleKnowledge({
  knowledge,
  colors,
}: {
  knowledge: HandCard['knowledge']
  colors: string[]
}) {
  return (
    <span className={styles.knowledge} aria-hidden='true'>
      <span className={styles.knowRow}>
        {colors.map(c => (
          <span
            key={c}
            className={styles.knowPip}
            data-color={c}
            data-possible={knowledge.colors.includes(c)}
          />
        ))}
      </span>
      <span className={styles.knowRow}>
        {[1, 2, 3, 4, 5].map(v => (
          <span key={v} className={styles.knowValue} data-possible={knowledge.values.includes(v)}>
            {v}
          </span>
        ))}
      </span>
    </span>
  )
}
