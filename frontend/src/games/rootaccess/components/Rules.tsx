import { useTranslation } from 'react-i18next'
import { CARD_META, type CardName } from './CardDisplay'
import styles from './Rules.module.css'

interface Props {
  /**
   * Cards currently in the player's hand — highlighted in the reference table.
   * Accepts string[] (the generic contract with the rules modal) and narrows
   * to CardName internally at lookup time so consumers don't need to cast.
   */
  handCards?: string[]
}

const CARD_ORDER: CardName[] = [
  'backdoor',
  'ping',
  'sniffer',
  'buffer_overflow',
  'firewall',
  'reboot',
  'debugger',
  'swap',
  'encrypted_key',
  'root',
]

const CARD_COUNTS: Record<CardName, number> = {
  backdoor: 2,
  ping: 6,
  sniffer: 2,
  buffer_overflow: 2,
  firewall: 2,
  reboot: 2,
  debugger: 2,
  swap: 1,
  encrypted_key: 1,
  root: 1,
}

// Literal keys (not built from the card name) so the locale key check can
// see every key this component uses.
const CARD_EFFECT_KEYS: Record<CardName, string> = {
  backdoor: 'rootaccess.cardEffects.backdoor',
  ping: 'rootaccess.cardEffects.ping',
  sniffer: 'rootaccess.cardEffects.sniffer',
  buffer_overflow: 'rootaccess.cardEffects.buffer_overflow',
  firewall: 'rootaccess.cardEffects.firewall',
  reboot: 'rootaccess.cardEffects.reboot',
  debugger: 'rootaccess.cardEffects.debugger',
  swap: 'rootaccess.cardEffects.swap',
  encrypted_key: 'rootaccess.cardEffects.encrypted_key',
  root: 'rootaccess.cardEffects.root',
}

// Mirrors the engine's tokensToWin.
const TOKENS_TO_WIN: [players: number, tokens: number][] = [
  [2, 7],
  [3, 5],
  [4, 4],
  [5, 3],
]

/** @package */
export function RootAccessRules({ handCards = [] }: Props) {
  const { t } = useTranslation()

  return (
    <div className={styles.root}>
      <section className={styles.section}>
        <h3 className={styles.heading}>{t('rootaccess.objective')}</h3>
        <p className={styles.text}>{t('rootaccess.objectiveDesc')}</p>
        <table className={styles.tokensTable}>
          <thead>
            <tr>
              <th>{t('rootaccess.tokensPlayers')}</th>
              <th>{t('rootaccess.tokensToWin')}</th>
            </tr>
          </thead>
          <tbody>
            {TOKENS_TO_WIN.map(([players, tokens]) => (
              <tr key={players}>
                <td>{players}</td>
                <td>{tokens}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

      <section className={styles.section}>
        <h3 className={styles.heading}>{t('rootaccess.turnFlow')}</h3>
        <ol className={styles.list}>
          <li>{t('rootaccess.drawCard')}</li>
          <li>{t('rootaccess.playCard')}</li>
          <li>{t('rootaccess.debuggerRule')}</li>
        </ol>
      </section>

      <section className={styles.section}>
        <h3 className={styles.heading}>{t('rootaccess.winConditions')}</h3>
        <ul className={styles.list}>
          <li>{t('rootaccess.winLastStanding')}</li>
          <li>{t('rootaccess.winHighest')}</li>
          <li>{t('rootaccess.winBackdoor')}</li>
          <li>{t('rootaccess.winSharedGoal')}</li>
        </ul>
      </section>

      <section className={styles.section}>
        <h3 className={styles.heading}>{t('rootaccess.cardReference')}</h3>
        <table className={styles.cardTable}>
          <thead>
            <tr>
              <th>{t('rootaccess.cardValue')}</th>
              <th>{t('rootaccess.cardName')}</th>
              <th>{t('rootaccess.cardQty')}</th>
              <th>{t('rootaccess.cardEffect')}</th>
            </tr>
          </thead>
          <tbody>
            {CARD_ORDER.map(card => {
              const meta = CARD_META[card]
              const inHand = handCards.includes(card)
              return (
                <tr key={card} className={inHand ? styles.inHand : undefined}>
                  <td className={styles.cardValue}>{meta.value}</td>
                  <td className={styles.cardName}>{meta.label}</td>
                  <td className={styles.cardCount}>{CARD_COUNTS[card]}</td>
                  <td className={styles.cardEffect}>{t(CARD_EFFECT_KEYS[card])}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </section>

      <section className={styles.section}>
        <h3 className={styles.heading}>{t('rootaccess.specialRules')}</h3>
        <ul className={styles.list}>
          <li>{t('rootaccess.ruleEncrypted')}</li>
          <li>{t('rootaccess.ruleFirewall')}</li>
          <li>{t('rootaccess.ruleRoot')}</li>
        </ul>
      </section>
    </div>
  )
}
