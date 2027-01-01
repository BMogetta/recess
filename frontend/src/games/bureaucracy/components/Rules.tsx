import { useTranslation } from 'react-i18next'
import rulebook from '@/ui/rulebook/Rulebook.module.css'
import { DOSSIER_ART } from './cardData'
import { DossierGlyph } from './DossierGlyph'
import styles from './Rules.module.css'
import { DOSSIER_TYPES } from './types'

const SECTIONS: { heading: string; items: string[]; ordered?: boolean }[] = [
  { heading: 'objective', items: ['objectiveDesc'] },
  { heading: 'tray', items: ['trayDesc'] },
  {
    heading: 'setup',
    items: ['setupTwo', 'setupDeal', 'setupSecret', 'setupFirst'],
    ordered: true,
  },
  {
    heading: 'round',
    items: ['roundOffer', 'roundRespond', 'roundForced', 'roundTake', 'roundNext'],
    ordered: true,
  },
  { heading: 'judge', items: ['judgeRight', 'judgeWrong'] },
  { heading: 'end', items: ['endSanction', 'endEmpty'] },
  { heading: 'leaving', items: ['leavingDesc'] },
]

/** Rules modal content for Bureaucracy. @package */
export function BureaucracyRules() {
  const { t } = useTranslation()
  return (
    <div className={rulebook.root}>
      {SECTIONS.map(s => {
        const List = s.ordered ? 'ol' : 'ul'
        return (
          <section key={s.heading} className={rulebook.section}>
            <h3 className={rulebook.heading}>{t(`bureaucracy.rules.${s.heading}`)}</h3>
            {s.items.length === 1 ? (
              <p className={rulebook.text}>{t(`bureaucracy.rules.${s.items[0]}`)}</p>
            ) : (
              <List className={rulebook.list}>
                {s.items.map(i => (
                  <li key={i}>{t(`bureaucracy.rules.${i}`)}</li>
                ))}
              </List>
            )}
          </section>
        )
      })}
      <section className={rulebook.section}>
        <h3 className={rulebook.heading}>{t('bureaucracy.rules.dossiers')}</h3>
        <ul className={styles.types}>
          {DOSSIER_TYPES.map(type => (
            <li key={type} className={styles.type}>
              <span className={styles.glyph} data-tint={DOSSIER_ART[type].tint}>
                <DossierGlyph glyph={DOSSIER_ART[type].glyph} />
              </span>
              {t(`bureaucracy.types.${type}`)}
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}
