import { useTranslation } from 'react-i18next'
import { Icon } from '@/ui/icons'
import { Menu, MenuItem } from '@/ui/popover'
import styles from './HandSortMenu.module.css'
import type { HandSortMode } from './handOrder'

interface Props {
  mode: HandSortMode
  modes: readonly HandSortMode[]
  onChange: (mode: HandSortMode) => void
  /** Labels a game overrides (Central Yard sorts "by goods", not "by type"). */
  labels?: Partial<Record<HandSortMode, string>>
}

const KEYS = {
  drawn: 'game.handSort.modes.drawn',
  value: 'game.handSort.modes.value',
  suit: 'game.handSort.modes.suit',
  type: 'game.handSort.modes.type',
  manual: 'game.handSort.modes.manual',
} as const

/**
 * Sort menu for the local player's hand: a small button (pin it through the
 * `toolbar` slot of `CardHand`) whose menu lists the game's orders. The
 * current order is checked and named on the button.
 */
export function HandSortMenu({ mode, modes, onChange, labels = {} }: Props) {
  const { t } = useTranslation()
  const label = (m: HandSortMode) => labels[m] ?? t(KEYS[m])
  const name = t('game.handSort.button', { mode: label(mode) })
  return (
    <Menu
      label={name}
      trigger={
        <>
          <Icon name='sort' size='sm' />
          <span className={styles.current}>{label(mode)}</span>
        </>
      }
      placement='top-end'
      triggerClassName={styles.trigger}
      testId='hand-sort'
    >
      {modes.map(m => (
        <MenuItem key={m} onClick={() => onChange(m)} testId={`hand-sort-${m}`}>
          <span className={styles.check} aria-hidden='true'>
            {m === mode ? '✓' : ''}
          </span>
          {label(m)}
          {m === mode && <span className={styles.srOnly}> {t('game.handSort.current')}</span>}
        </MenuItem>
      ))}
      {/* Visible help only: a menu holds menu items, and screen readers get
          the same text as the hand's description (CardHand reorderHint). */}
      <p className={styles.note} aria-hidden='true'>
        {t('game.handSort.reorderNote')}
      </p>
    </Menu>
  )
}
