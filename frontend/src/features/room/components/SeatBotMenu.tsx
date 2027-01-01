import { useTranslation } from 'react-i18next'
import type { BotProfile } from '@/lib/schema-generated.zod'
import { Menu, MenuItem } from '@/ui/popover'
import { botProfileName } from '@/utils/botNames'
import styles from '../Room.module.css'

interface SeatBotMenuProps {
  /** 1-based seat number, for the accessible name. */
  seat: number
  /** Position among the empty seats, for test ids. */
  index: number
  profiles: BotProfile[]
  /** The room's game: picks each profile's measured strength for it. */
  gameId?: string
  adding: boolean
  onAddBot: (profile: string) => void
}

/**
 * An empty seat's add-bot menu: the seat itself is the trigger and the
 * menu lists the bot profiles the add-bot panel offers. Choosing one adds
 * that bot at once.
 */
export function SeatBotMenu({ seat, index, profiles, gameId, adding, onAddBot }: SeatBotMenuProps) {
  const { t } = useTranslation()
  return (
    <Menu
      label={t('room.addBotToSeat', { n: seat })}
      placement='bottom'
      triggerClassName={styles.seatTrigger}
      testId={`empty-seat-add-bot-${index}`}
      trigger={
        <span className={`btn btn-ghost btn-sm ${styles.seatAddBot}`}>
          {adding ? t('room.addingBot') : t('room.addBot')}
        </span>
      }
    >
      {profiles.map(p => {
        const strength = gameId ? p.strength?.[gameId] : undefined
        return (
          <MenuItem
            key={p.name}
            disabled={adding}
            testId={`empty-seat-${index}-bot-${p.name}`}
            onClick={() => onAddBot(p.name)}
          >
            {strength
              ? t('room.botRatingOption', {
                  name: botProfileName(t, p.name),
                  rating: Math.round(strength.rating),
                })
              : botProfileName(t, p.name)}
          </MenuItem>
        )
      })}
    </Menu>
  )
}
