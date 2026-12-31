import { Card } from '@/ui/cards'
import { testId } from '@/utils/testId'
import styles from './CardDisplay.module.css'
import { CardFace } from './CardFace'

/** @package */
export type CardName =
  | 'backdoor'
  | 'ping'
  | 'sniffer'
  | 'buffer_overflow'
  | 'firewall'
  | 'reboot'
  | 'debugger'
  | 'swap'
  | 'encrypted_key'
  | 'root'

interface CardMeta {
  label: string
  value: number
}

/** @package */
const CARD_META: Record<CardName, CardMeta> = {
  backdoor: {
    label: 'BACKDOOR',
    value: 0,
  },
  ping: {
    label: 'PING',
    value: 1,
  },
  sniffer: {
    label: 'SNIFFER',
    value: 2,
  },
  buffer_overflow: {
    label: 'BUFFER_OVERFLOW',
    value: 3,
  },
  firewall: {
    label: 'FIREWALL',
    value: 4,
  },
  reboot: {
    label: 'REBOOT',
    value: 5,
  },
  debugger: {
    label: 'DEBUGGER',
    value: 6,
  },
  swap: {
    label: 'SWAP',
    value: 7,
  },
  encrypted_key: {
    label: 'ENCRYPTED_KEY',
    value: 8,
  },
  root: {
    label: 'ROOT',
    value: 9,
  },
}

interface Props {
  card: CardName
  selected?: boolean
  disabled?: boolean
  faceDown?: boolean
  onClick?: () => void
  className?: string
}

/** @package */
export function CardDisplay({
  card,
  selected = false,
  disabled = false,
  faceDown = false,
  onClick,
  className = '',
}: Props) {
  return (
    <div
      {...testId('card-display')}
      data-selected={selected}
      data-disabled={disabled}
      data-facedown={faceDown}
      className={[styles.wrapper, selected ? styles.selected : '', className]
        .filter(Boolean)
        .join(' ')}
    >
      <Card
        front={
          <div className={styles.face}>
            <CardFace card={card} />
          </div>
        }
        faceDown={faceDown}
        disabled={disabled}
        onClick={onClick}
      />
    </div>
  )
}

/**
 * Locale key of each card's rules text, printed on the face and in the rules
 * table. Literal keys (not built from the card name) so the locale key check
 * can see every key.
 * @package
 */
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

/** @package */
export { CARD_EFFECT_KEYS, CARD_META }
