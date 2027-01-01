import { useTranslation } from 'react-i18next'
import styles from '@/ui/rulebook/Rulebook.module.css'

const SECTIONS: { heading: string; items: string[]; ordered?: boolean }[] = [
  { heading: 'objective', items: ['objectiveDesc'] },
  { heading: 'setup', items: ['setupMarket', 'setupDeal', 'setupGuards'] },
  {
    heading: 'actions',
    items: ['actionTake', 'actionExchange', 'actionGuards', 'actionSell'],
    ordered: true,
  },
  { heading: 'roundEnd', items: ['roundEndStacks', 'roundEndDeck'] },
  { heading: 'scoring', items: ['scoringTotal', 'scoringYard', 'scoringTies'] },
  { heading: 'modes', items: ['modeStandard', 'modeQuick'] },
]

/** Rules modal content for Central Yard. @package */
export function CentralYardRules() {
  const { t } = useTranslation()
  return (
    <div className={styles.root}>
      {SECTIONS.map(s => {
        const List = s.ordered ? 'ol' : 'ul'
        return (
          <section key={s.heading} className={styles.section}>
            <h3 className={styles.heading}>{t(`centralyard.rules.${s.heading}`)}</h3>
            {s.items.length === 1 ? (
              <p className={styles.text}>{t(`centralyard.rules.${s.items[0]}`)}</p>
            ) : (
              <List className={styles.list}>
                {s.items.map(i => (
                  <li key={i}>{t(`centralyard.rules.${i}`)}</li>
                ))}
              </List>
            )}
          </section>
        )
      })}
    </div>
  )
}
