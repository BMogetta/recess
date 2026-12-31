import { useTranslation } from 'react-i18next'
import type { QuickReactionKind } from '@/lib/schema-generated.zod'
import { Icon } from '@/ui/icons'
import { Menu, MenuItem } from '@/ui/popover'
import styles from './ReactionPicker.module.css'
import { QUICK_REACTIONS, REACTION_GLYPHS, type ShownReaction } from './reactions'

interface Props {
  onPick: (kind: QuickReactionKind) => void
  /** Greys the choices out (a send in flight or the short cooldown after it). */
  disabled?: boolean
  triggerClassName?: string
  /**
   * The local player's reaction while it is on screen. The trigger shows its
   * emoji, so the sender sees it even in games that draw no own seat avatar.
   */
  current?: ShownReaction
}

/** Smile button that opens the preset reactions as a menu. */
export function ReactionPicker({ onPick, disabled = false, triggerClassName, current }: Props) {
  const { t } = useTranslation()
  return (
    <Menu
      label={t('game.reactions.open')}
      trigger={
        current ? (
          <span key={current.id} className={styles.current} aria-hidden='true'>
            {REACTION_GLYPHS[current.kind]}
          </span>
        ) : (
          <Icon name='smile' />
        )
      }
      triggerClassName={triggerClassName}
      menuClassName={styles.menu}
      testId='reactions'
    >
      {QUICK_REACTIONS.map(({ kind, glyph }) => (
        <MenuItem
          key={kind}
          disabled={disabled}
          onClick={() => onPick(kind)}
          testId={`reaction-${kind}`}
        >
          <span className={styles.glyph} aria-hidden='true'>
            {glyph}
          </span>
          {t(`game.reactions.${kind}`)}
        </MenuItem>
      ))}
    </Menu>
  )
}
