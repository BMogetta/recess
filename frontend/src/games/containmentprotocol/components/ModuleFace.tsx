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
  if (isCableColor(color) && value > 0) {
    const record = moduleRecord(color, value)
    return (
      <CardFaceFrame
        className={styles.face}
        style={{ '--cp-tint': tintColor(record.art.tint) } as CSSProperties}
        data-system={color}
        aria-hidden='true'
      >
        <BlueprintSheet>
          <WarningBand pattern={record.art.band} />
          <FitText className={styles.labelStart}>SYS-{record.letter}</FitText>
          <FitText className={styles.labelEnd}>
            {t('containmentprotocol.cable', { color: t(`containmentprotocol.colors.${color}`) })}
          </FitText>
          <HazardPlacard
            className={styles.placard}
            shape={record.art.shape}
            label={record.letter}
            value={String(value)}
          />
          <BuildDiagram className={styles.diagram} value={value} />
          <FitText className={styles.footStart}>MOD-0{value}</FitText>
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
  return (
    <CardFaceFrame
      className={styles.face}
      style={{ '--cp-tint': tintColor(SEALED_ART.tint) } as CSSProperties}
      data-system='hidden'
      data-touched={knowledge?.touched || undefined}
      aria-hidden='true'
    >
      <BlueprintSheet>
        <WarningBand pattern={SEALED_ART.band} />
        <FitText className={styles.labelStart}>SYS-?</FitText>
        <FitText className={styles.labelEnd}>{t('containmentprotocol.unread')}</FitText>
        <HazardPlacard
          className={styles.placard}
          shape={SEALED_ART.shape}
          label={t('containmentprotocol.sealed')}
          value={knowledge?.value_clue ? String(knowledge.value_clue) : '?'}
        />
        <ClueChips
          className={styles.clues}
          caption={t('containmentprotocol.clues')}
          chips={chips}
          possible={knowledge?.values ?? [1, 2, 3, 4, 5]}
        />
        <RedactionBars className={styles.redaction} />
        <FitText className={styles.footStart}>MOD-??</FitText>
        <FitText className={styles.footEnd}>{t('containmentprotocol.facesAway')}</FitText>
      </BlueprintSheet>
    </CardFaceFrame>
  )
}
