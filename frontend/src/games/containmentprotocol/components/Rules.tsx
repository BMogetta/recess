import { useTranslation } from 'react-i18next'
import styles from '@/ui/rulebook/Rulebook.module.css'

const SECTIONS: { heading: string; items: string[]; ordered?: boolean }[] = [
  { heading: 'objective', items: ['objectiveDesc'] },
  { heading: 'hidden', items: ['hiddenOwn', 'hiddenOthers'] },
  { heading: 'setup', items: ['setupDeck', 'setupHands', 'setupTokens'] },
  { heading: 'actions', items: ['actionClue', 'actionDiscard', 'actionPlay'], ordered: true },
  { heading: 'special', items: ['specialFive', 'specialFaults', 'specialTalk'] },
  { heading: 'end', items: ['endVictory', 'endDefeat', 'endDeck'] },
  { heading: 'modes', items: ['modeBase', 'modeAdvanced'] },
  { heading: 'rating', items: ['ratingTable'] },
]

/** Rules modal content for Containment Protocol. @package */
export function ContainmentProtocolRules() {
  const { t } = useTranslation()
  return (
    <div className={styles.root}>
      {SECTIONS.map(s => {
        const List = s.ordered ? 'ol' : 'ul'
        return (
          <section key={s.heading} className={styles.section}>
            <h3 className={styles.heading}>{t(`containmentprotocol.rules.${s.heading}`)}</h3>
            {s.items.length === 1 ? (
              <p className={styles.text}>{t(`containmentprotocol.rules.${s.items[0]}`)}</p>
            ) : (
              <List className={styles.list}>
                {s.items.map(i => (
                  <li key={i}>{t(`containmentprotocol.rules.${i}`)}</li>
                ))}
              </List>
            )}
          </section>
        )
      })}
    </div>
  )
}
