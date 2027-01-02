import { testId } from '@/utils/testId'
import styles from './ModuleCard.module.css'
import { ModuleFace } from './ModuleFace'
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
 * One module card in a slot, with its clue knowledge under it. The face
 * (ModuleFace) shows the system by placard shape, band pattern and letter as
 * well as tint, so colour is never the only cue; a hidden card shows what
 * the clues say. Interactive cards are buttons; others are images.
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
      <span className={styles.card} data-facedown={!faceUp}>
        <ModuleFace color={color} value={value} knowledge={knowledge} />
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
 * What clues say about a hand card: the colors and values still possible.
 * Ruled-out options are not drawn, and a row whose answer is known is left
 * out, because the card itself shows it (tinted by its system, or with its
 * value on the placard). Decorative; the card's accessible name carries the
 * same facts.
 * @package
 */
export function ModuleKnowledge({
  knowledge,
  colors,
}: {
  knowledge: HandCard['knowledge']
  colors: string[]
}) {
  const possibleColors = colors.filter(c => knowledge.colors.includes(c))
  const possibleValues = [1, 2, 3, 4, 5].filter(v => knowledge.values.includes(v))
  const showColors = possibleColors.length > 1
  const showValues = possibleValues.length > 1
  if (!showColors && !showValues) return null
  return (
    <span className={styles.knowledge} aria-hidden='true'>
      {showColors && (
        <span className={styles.knowRow}>
          {possibleColors.map(c => (
            <span key={c} className={styles.knowPip} data-color={c} />
          ))}
        </span>
      )}
      {showValues && (
        <span className={styles.knowRow}>
          {possibleValues.map(v => (
            <span key={v} className={styles.knowValue}>
              {v}
            </span>
          ))}
        </span>
      )}
    </span>
  )
}
