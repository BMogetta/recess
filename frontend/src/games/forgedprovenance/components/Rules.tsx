import type { CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import rulebook from '@/ui/rulebook/Rulebook.module.css'
import { Crate } from './Crate'
import { Emblem } from './Emblem'
import { IDENTITY_ART } from './identityData'
import styles from './Rules.module.css'
import { IDENTITIES } from './types'

const SECTIONS: { heading: string; items: string[]; ordered?: boolean }[] = [
  { heading: 'objective', items: ['objectiveDesc'] },
  { heading: 'components', items: ['componentsDesc'] },
  { heading: 'setup', items: ['setupTiles', 'setupFirst'], ordered: true },
  {
    heading: 'placement',
    items: ['placementOpening', 'placementTurns', 'placementMustBid', 'placementFirstBid'],
    ordered: true,
  },
  {
    heading: 'bidding',
    items: ['biddingRaise', 'biddingPass', 'biddingMax', 'biddingEnd'],
    ordered: true,
  },
  {
    heading: 'appraisal',
    items: ['appraisalOwn', 'appraisalOthers', 'appraisalStop'],
    ordered: true,
  },
  { heading: 'result', items: ['resultSuccess', 'resultOwn', 'resultRival', 'resultSecret'] },
  { heading: 'next', items: ['nextNormal', 'nextRival', 'nextOwn'] },
  { heading: 'end', items: ['endSeals', 'endLast'] },
  { heading: 'leaving', items: ['leavingDesc'] },
]

/** Rules modal content for Forged Provenance. @package */
export function ForgedProvenanceRules() {
  const { t } = useTranslation()
  return (
    <div className={rulebook.root}>
      {SECTIONS.map(s => {
        const List = s.ordered ? 'ol' : 'ul'
        return (
          <section key={s.heading} className={rulebook.section}>
            <h3 className={rulebook.heading}>{t(`forgedprovenance.rules.${s.heading}`)}</h3>
            {s.items.length === 1 ? (
              <p className={rulebook.text}>{t(`forgedprovenance.rules.${s.items[0]}`)}</p>
            ) : (
              <List className={rulebook.list}>
                {s.items.map(i => (
                  <li key={i}>{t(`forgedprovenance.rules.${i}`)}</li>
                ))}
              </List>
            )}
          </section>
        )
      })}
      <section className={rulebook.section}>
        <h3 className={rulebook.heading}>{t('forgedprovenance.rules.crates')}</h3>
        <ul className={styles.items}>
          <li className={styles.item}>
            <span className={styles.piece}>
              <Crate state='sealed' />
            </span>
            {t('forgedprovenance.rules.crateSealed')}
          </li>
          <li className={styles.item}>
            <span className={styles.piece}>
              <Crate state='relic' />
            </span>
            {t('forgedprovenance.tiles.relic')}
          </li>
          <li className={styles.item}>
            <span className={styles.piece}>
              <Crate state='forgery' />
            </span>
            {t('forgedprovenance.tiles.forgery')}
          </li>
        </ul>
      </section>
      <section className={rulebook.section}>
        <h3 className={rulebook.heading}>{t('forgedprovenance.rules.identities')}</h3>
        <ul className={styles.items}>
          {IDENTITIES.map(id => (
            <li key={id} className={styles.item}>
              <span
                className={styles.emblem}
                style={{ '--fp-ink': IDENTITY_ART[id].ink } as CSSProperties}
              >
                <Emblem glyph={IDENTITY_ART[id].emblem} />
              </span>
              {t(`forgedprovenance.identities.${id}`)}
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}
