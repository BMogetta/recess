import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { CardFaceFrame, FitText } from '@/ui/cards'
import { CaseStamp } from './CaseStamp'
import { DOSSIER_ART, tintColor } from './cardData'
import styles from './DossierFace.module.css'
import { FolderSheet } from './FolderSheet'
import { COPIES_PER_TYPE, type DossierType } from './types'

interface Props {
  type: DossierType
  selected?: boolean
}

/**
 * Face of a dossier: a manila case folder with the case code on its tab,
 * the type's name, its rubber stamp (outline, ring and glyph) and a footer
 * with the copies in the deck. Decorative: whatever shows the card names it.
 * @package
 */
export function DossierFace({ type, selected = false }: Props) {
  const { t } = useTranslation()
  const art = DOSSIER_ART[type]
  return (
    <CardFaceFrame
      selected={selected}
      style={{ '--bu-tint': tintColor(art.tint) } as CSSProperties}
      data-dossier={type}
      aria-hidden='true'
    >
      <FolderSheet tab={art.tab} tabLabel={<FitText className={styles.code}>{art.code}</FitText>}>
        <FitText className={styles.title}>{t(`bureaucracy.types.${type}`)}</FitText>
        <CaseStamp className={styles.stamp} frame={art.frame} ring={art.ring} glyph={art.glyph} />
        <FitText className={styles.footStart}>{t('bureaucracy.caseFile')}</FitText>
        <FitText className={styles.footEnd}>
          {t('bureaucracy.copies', { n: COPIES_PER_TYPE })}
        </FitText>
      </FolderSheet>
    </CardFaceFrame>
  )
}
