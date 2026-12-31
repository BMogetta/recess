import type { AppHotkey } from '@tanstack/react-hotkeys'
import { type ReactNode, useId } from 'react'
import { useTranslation } from 'react-i18next'
import { GAME_SHORTCUTS } from '@/games/registry'
import { HAND_HOTKEYS } from '@/ui/cards'
import { Icon } from '@/ui/icons'
import { ModalOverlay } from '@/ui/ModalOverlay'
import {
  actionLabel,
  FixedKeys,
  GLOBAL_FIXED_SHORTCUTS,
  GLOBAL_HOTKEYS,
  HotkeyKeys,
  type Shortcut,
} from '@/ui/shortcuts'
import { BOARD_STAGE_SHORTCUTS, STAGE_HOTKEYS } from '@/ui/stage'
import { testId } from '@/utils/testId'
import styles from './ShortcutsOverlay.module.css'
import { useEffectiveAppHotkeys } from './useEffectiveAppHotkeys'

interface Props {
  /** The game on screen, whose keys are added; null outside a game. */
  gameId: string | null
  onClose: () => void
}

/**
 * Lists the keyboard shortcuts that work here, with the player's current
 * binding of each: the global actions, then in a game the board stage keys
 * (when it has a stage), the hand keys (when it has a hand) and the game's
 * own. Everything comes from the action catalog, the same one the settings
 * rebind, so the list cannot drift from what the keys do.
 */
export function ShortcutsOverlay({ gameId, onClose }: Props) {
  const { t } = useTranslation()
  const uid = useId()
  const titleId = `${uid}-title`
  const appHotkeys = useEffectiveAppHotkeys()
  const game = gameId ? GAME_SHORTCUTS[gameId] : undefined
  const gameName = gameId ? t(`lobby.gameNames.${gameId}`, { defaultValue: gameId }) : ''
  const pick = (ids: string[]) =>
    ids.map(id => appHotkeys[id]).filter((a): a is AppHotkey => a !== undefined)
  const gameActions = game ? pick(Object.keys(game.hotkeys)) : []

  return (
    <ModalOverlay onClose={onClose}>
      <div
        className={styles.dialog}
        role='dialog'
        aria-modal='true'
        aria-labelledby={titleId}
        {...testId('shortcuts-overlay')}
      >
        <header className={styles.header}>
          <h2 className={styles.title} id={titleId}>
            {t('shortcuts.title')}
          </h2>
          <button
            type='button'
            className='btn btn-ghost btn-sm'
            onClick={onClose}
            aria-label={t('common.close')}
            {...testId('shortcuts-close')}
          >
            <Icon name='close' />
          </button>
        </header>

        <div className={styles.body}>
          <p className={styles.hint}>{t('shortcuts.rebindHint')}</p>

          <Section id={`${uid}-general`} title={t('shortcuts.general.title')} tid='general'>
            <ActionList
              actions={pick(Object.keys(GLOBAL_HOTKEYS))}
              fixed={GLOBAL_FIXED_SHORTCUTS}
            />
          </Section>

          {game?.boardStage && (
            <Section
              id={`${uid}-stage`}
              title={t('shortcuts.stage.title')}
              hint={t('shortcuts.stage.hint')}
              tid='stage'
            >
              <ActionList
                actions={pick(Object.keys(STAGE_HOTKEYS))}
                fixed={BOARD_STAGE_SHORTCUTS}
              />
            </Section>
          )}

          {game?.hand && (
            <Section id={`${uid}-hand`} title={t('shortcuts.hand.title')} tid='hand'>
              {/* Arrow keys between cards come with the game's own keys: only
                  hands built on CardHand have them. */}
              <ActionList actions={pick(Object.keys(HAND_HOTKEYS))} fixed={[]} />
            </Section>
          )}

          {gameId && (
            <Section id={`${uid}-game`} title={gameName} tid='game'>
              {gameActions.length > 0 || (game?.fixed.length ?? 0) > 0 ? (
                <ActionList actions={gameActions} fixed={game?.fixed ?? []} />
              ) : (
                <p className={styles.empty}>{t('shortcuts.noGameKeys')}</p>
              )}
            </Section>
          )}
        </div>
      </div>
    </ModalOverlay>
  )
}

function Section({
  id,
  title,
  hint,
  tid,
  children,
}: {
  id: string
  title: string
  hint?: string
  tid: string
  children: ReactNode
}) {
  return (
    <section className={styles.section} aria-labelledby={id} {...testId(`shortcuts-${tid}`)}>
      <h3 className={styles.sectionTitle} id={id}>
        {title}
      </h3>
      {hint && <p className={styles.hint}>{hint}</p>}
      {children}
    </section>
  )
}

/** Actions that share a `meta.group` (the nine hand keys) collapse into one row. */
function groupActions(actions: AppHotkey[]): AppHotkey[][] {
  const rows: AppHotkey[][] = []
  for (const a of actions) {
    const last = rows[rows.length - 1]
    if (last && a.meta?.group && last[0].meta?.group === a.meta.group) last.push(a)
    else rows.push([a])
  }
  return rows
}

function ActionList({ actions, fixed }: { actions: AppHotkey[]; fixed: readonly Shortcut[] }) {
  const { t } = useTranslation()
  return (
    <dl className={styles.list}>
      {groupActions(actions).map(row => {
        const first = row[0]
        const label =
          row.length > 1 && first.meta?.group ? t(first.meta.group) : actionLabel(first, t)
        return (
          <div key={first.id} className={styles.row} {...testId(`shortcut-${first.id}`)}>
            <dt className={styles.keys}>
              {row.map(a => (
                <HotkeyKeys key={a.id} binding={a.hotkey} />
              ))}
            </dt>
            <dd className={styles.action}>{label}</dd>
          </div>
        )
      })}
      {fixed.map(s => (
        <div key={s.action} className={styles.row} {...testId(`shortcut-${s.action}`)}>
          <dt className={styles.keys}>
            <FixedKeys keys={s.keys} />
          </dt>
          <dd className={styles.action}>{t(s.action)}</dd>
        </div>
      ))}
    </dl>
  )
}
