import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { CardFaceFrame, FitText } from '@/ui/cards'
import { BlueprintSheet } from './BlueprintSheet'
import { BuildDiagram } from './BuildDiagram'
import { ClueChips } from './ClueChips'
import { moduleRecord, SEALED_ART, SYSTEM_ART, tintColor } from './cardData'
import { HazardPlacard } from './HazardPlacard'
import { colorLetter, isCableColor } from './logic'
import styles from './ModuleFace.module.css'
import { RedactionBars } from './RedactionBars'
import type { HandCard } from './types'
import { WarningBand } from './WarningBand'

interface Props {
  /** Cable colour; empty when the viewer cannot see the card. */
  color: string
  value: number
  /** Clue knowledge, shown on a hidden card. */
  knowledge?: HandCard['knowledge']
}

/**
 * Lab schematic face of a module card. Face up: the system's warning band,
 * a label row, its hazard placard with letter and value, the build diagram
 * and a footer with the module code and its copies. Hidden: a sealed
 * placard with the value clue (or "?"), clue chips and redaction bars.
 * Decorative: ModuleCard names the card.
 * @package
 */
export function ModuleFace({ color, value, knowledge }: Props) {
  const { t } = useTranslation()
  // A card the clues pin down is drawn as what it is: the colour tints the
  // sealed card, and a known colour and value together reveal the whole face.
  const knownColors = knowledge?.colors ?? []
  const knownColor =
    knownColors.length === 1 && isCableColor(knownColors[0]) ? knownColors[0] : null
  const knownValue =
    knowledge?.value_clue || (knowledge?.values?.length === 1 ? knowledge.values[0] : 0)
  const seenColor = isCableColor(color) && value > 0 ? color : knownColor
  const seenValue = value > 0 ? value : knownValue
  if (seenColor && seenValue) {
    const record = moduleRecord(seenColor, seenValue)
    return (
      <CardFaceFrame
        className={styles.face}
        style={{ '--cp-tint': tintColor(record.art.tint) } as CSSProperties}
        data-system={seenColor}
        aria-hidden='true'
      >
        <BlueprintSheet>
          <WarningBand pattern={record.art.band} />
          <FitText className={styles.labelStart}>SYS-{record.letter}</FitText>
          <FitText className={styles.labelEnd}>
            {t('containmentprotocol.cable', {
              color: t(`containmentprotocol.colors.${seenColor}`),
            })}
          </FitText>
          <HazardPlacard
            className={styles.placard}
            shape={record.art.shape}
            label={record.letter}
            value={String(seenValue)}
          />
          <BuildDiagram className={styles.diagram} value={seenValue} />
          <FitText className={styles.footStart}>MOD-0{seenValue}</FitText>
          <FitText className={styles.footEnd}>
            {t('containmentprotocol.copies', { n: record.copies })}
          </FitText>
        </BlueprintSheet>
      </CardFaceFrame>
    )
  }
  const chips = (knowledge?.color_clues ?? []).filter(isCableColor).map(c => ({
    letter: colorLetter(c),
    tint: tintColor(SYSTEM_ART[c].tint),
  }))
  const art = knownColor ? SYSTEM_ART[knownColor] : SEALED_ART
  return (
    <CardFaceFrame
      className={styles.face}
      style={{ '--cp-tint': tintColor(art.tint) } as CSSProperties}
      data-system={knownColor ?? 'hidden'}
      data-touched={knowledge?.touched || undefined}
      aria-hidden='true'
    >
      <BlueprintSheet>
        <WarningBand pattern={art.band} />
        <FitText className={styles.labelStart}>
          SYS-{knownColor ? colorLetter(knownColor) : '?'}
        </FitText>
        <FitText className={styles.labelEnd}>
          {knownColor
            ? t('containmentprotocol.cable', {
                color: t(`containmentprotocol.colors.${knownColor}`),
              })
            : t('containmentprotocol.unread')}
        </FitText>
        <HazardPlacard
          className={styles.placard}
          shape={art.shape}
          label={knownColor ? colorLetter(knownColor) : t('containmentprotocol.sealed')}
          value={knownValue ? String(knownValue) : '?'}
        />
        {knownColor && knownValue ? null : (
          <ClueChips
            className={styles.clues}
            caption={t('containmentprotocol.clues')}
            chips={knownColor ? null : chips}
            possible={knownValue ? null : (knowledge?.values ?? [1, 2, 3, 4, 5])}
          />
        )}
        <RedactionBars className={styles.redaction} />
        <FitText className={styles.footStart}>MOD-??</FitText>
        <FitText className={styles.footEnd}>{t('containmentprotocol.facesAway')}</FitText>
      </BlueprintSheet>
    </CardFaceFrame>
  )
}
