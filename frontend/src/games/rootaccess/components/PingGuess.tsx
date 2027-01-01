import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import { CARD_META, type CardName } from './CardDisplay'
import styles from './PingGuess.module.css'

/** Every card a Ping may name: all but Ping itself. @package */
export const PING_GUESS_OPTIONS: readonly CardName[] = [
  'backdoor',
  'sniffer',
  'buffer_overflow',
  'firewall',
  'reboot',
  'debugger',
  'swap',
  'encrypted_key',
  'root',
]

interface Props {
  selected: CardName | null
  onGuess: (card: CardName) => void
}

/**
 * The Ping guess: one button per card it may name, with its value. It opens
 * beside the picked seat (`SeatTarget` follow-up).
 * @package
 */
export function PingGuess({ selected, onGuess }: Props) {
  const { t } = useTranslation()
  return (
    <fieldset className={styles.root} {...testId('ra-ping-guess')}>
      <legend className={styles.legend}>{t('rootaccess.guessCard')}</legend>
      <div className={styles.grid}>
        {PING_GUESS_OPTIONS.map(card => (
          <button
            key={card}
            type='button'
            className={styles.option}
            aria-pressed={selected === card}
            onClick={() => onGuess(card)}
            {...testId(`ra-guess-${card}`)}
          >
            <span className={styles.value} aria-hidden='true'>
              {CARD_META[card].value}
            </span>
            {CARD_META[card].label}
          </button>
        ))}
      </div>
    </fieldset>
  )
}
