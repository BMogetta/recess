import { useTranslation } from 'react-i18next'
import styles from '@/ui/rulebook/Rulebook.module.css'

const SECTIONS: { heading: string; items: string[]; ordered?: boolean }[] = [
  { heading: 'objective', items: ['objectiveDesc'] },
  { heading: 'modes', items: ['modeBase', 'modeOrders'] },
  {
    heading: 'turn',
    items: ['turnClaim', 'turnPlay', 'turnDraw'],
    ordered: true,
  },
  {
    heading: 'formations',
    items: ['tierColorRun', 'tierSameValue', 'tierColor', 'tierRun', 'tierSum'],
    ordered: true,
  },
  { heading: 'ties', items: ['tieTier', 'tieSum', 'tieFirst'], ordered: true },
  { heading: 'claiming', items: ['claimFull', 'claimProvable', 'claimPublic', 'claimLocked'] },
  { heading: 'winning', items: ['winLine', 'winMajority'] },
  { heading: 'orders', items: ['ordersLimit', 'ordersChampionLimit'] },
  {
    heading: 'orderCards',
    items: [
      'cardChampion',
      'cardVanguard',
      'cardSquire',
      'cardBlizzard',
      'cardTrench',
      'cardScout',
      'cardRedeploy',
      'cardAmbush',
      'cardDefector',
    ],
  },
]

/** Rules modal content for Borderwatch. @package */
export function BorderwatchRules() {
  const { t } = useTranslation()
  return (
    <div className={styles.root}>
      {SECTIONS.map(s => {
        const List = s.ordered ? 'ol' : 'ul'
        return (
          <section key={s.heading} className={styles.section}>
            <h3 className={styles.heading}>{t(`borderwatch.rules.${s.heading}`)}</h3>
            {s.items.length === 1 ? (
              <p className={styles.text}>{t(`borderwatch.rules.${s.items[0]}`)}</p>
            ) : (
              <List className={styles.list}>
                {s.items.map(i => (
                  <li key={i}>{t(`borderwatch.rules.${i}`)}</li>
                ))}
              </List>
            )}
          </section>
        )
      })}
    </div>
  )
}
