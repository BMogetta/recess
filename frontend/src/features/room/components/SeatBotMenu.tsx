import { useTranslation } from 'react-i18next'
import type { BotProfile } from '@/lib/schema-generated.zod'
import { Menu, MenuItem } from '@/ui/popover'
import { botProfileName } from '@/utils/botNames'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'

interface SeatBotMenuProps {
  /** Position among the empty seats, for test ids. */
  index: number
  profiles: BotProfile[]
  /** The room's game: picks each profile's measured strength for it. */
  gameId?: string
  /** An add started from this seat is in flight. */
  adding: boolean
  /** An add started from any seat is in flight: no seat opens its menu. */
  locked: boolean
  onAddBot: (profile: string) => void
}

/**
 * An empty seat's add-bot menu: the seat itself is the trigger and the
 * menu lists the bot profiles the add-bot panel offers. Choosing one adds
 * that bot at once.
 */
export function SeatBotMenu({
  index,
  profiles,
  gameId,
  adding,
  locked,
  onAddBot,
}: SeatBotMenuProps) {
  const { t } = useTranslation()
  const label = adding ? t('room.addingBot') : t('room.addBot')
  return (
    <>
      {/* The visible pill takes its place in the seat's flow, under the
          waiting text; the trigger below covers the whole seat and carries
          the same text as its name. */}
      <span
        className={`btn btn-ghost btn-sm ${styles.seatAddBot}`}
        aria-hidden='true'
        {...testId(`empty-seat-pill-${index}`)}
      >
        {label}
      </span>
      <Menu
        // Not "seat N": the server seats the bot at the lowest free seat.
        label={label}
        disabled={locked}
        busy={adding}
        placement='bottom'
        triggerClassName={styles.seatTrigger}
        testId={`empty-seat-add-bot-${index}`}
        trigger={null}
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
    </>
  )
}
