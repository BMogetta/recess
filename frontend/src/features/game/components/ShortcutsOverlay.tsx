import { Fragment, useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from '@/ui/icons'
import { ModalOverlay } from '@/ui/ModalOverlay'
import {
  type GameShortcuts,
  NAMED_KEYS,
  type Shortcut,
  type ShortcutChord,
  type ShortcutKey,
} from '@/ui/shortcuts'
import { BOARD_STAGE_SHORTCUTS } from '@/ui/stage'
import { testId } from '@/utils/testId'
import styles from './ShortcutsOverlay.module.css'

/** Keys of the overlay itself, listed first in every game. */
export const GENERAL_SHORTCUTS: readonly Shortcut[] = [
  { keys: [['?']], action: 'shortcuts.general.open' },
  { keys: [['escape']], action: 'shortcuts.general.close' },
]

interface Props {
  gameId: string
  /** The game's declared shortcuts; undefined for a game without a list. */
  game: GameShortcuts | undefined
  onClose: () => void
}

/**
 * Lists the keyboard shortcuts of the current game: the overlay's own keys,
 * the board stage keys when the game's board sits in a `BoardStage`, and the
 * game's own keys. Everything comes from data, so the list cannot drift from
 * what a game declares.
 */
export function ShortcutsOverlay({ gameId, game, onClose }: Props) {
  const { t } = useTranslation()
  const uid = useId()
  const titleId = `${uid}-title`
  const gameName = t(`lobby.gameNames.${gameId}`, { defaultValue: gameId })
  const own = game?.shortcuts ?? []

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
          <Section id={`${uid}-general`} title={t('shortcuts.general.title')} tid='general'>
            <ShortcutList shortcuts={GENERAL_SHORTCUTS} />
          </Section>

          {game?.boardStage && (
            <Section
              id={`${uid}-stage`}
              title={t('shortcuts.stage.title')}
              hint={t('shortcuts.stage.hint')}
              tid='stage'
            >
              <ShortcutList shortcuts={BOARD_STAGE_SHORTCUTS} />
            </Section>
          )}

          <Section id={`${uid}-game`} title={gameName} tid='game'>
            {own.length > 0 ? (
              <ShortcutList shortcuts={own} />
            ) : (
              <p className={styles.empty}>{t('shortcuts.noGameKeys')}</p>
            )}
          </Section>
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
  children: React.ReactNode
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

function ShortcutList({ shortcuts }: { shortcuts: readonly Shortcut[] }) {
  const { t } = useTranslation()
  return (
    <dl className={styles.list}>
      {shortcuts.map(s => (
        <div key={s.action} className={styles.row} {...testId(`shortcut-${s.action}`)}>
          <dt className={styles.keys}>
            {s.keys.map((chord, i) => (
              <Fragment key={chord.join('+')}>
                {i > 0 && <span className={styles.or}>{t('shortcuts.or')}</span>}
                <Chord chord={chord} />
              </Fragment>
            ))}
          </dt>
          <dd className={styles.action}>{t(s.action)}</dd>
        </div>
      ))}
    </dl>
  )
}

function Chord({ chord }: { chord: ShortcutChord }) {
  const { t } = useTranslation()
  return (
    <span className={styles.chord}>
      {chord.map((key, i) => (
        <Fragment key={key}>
          {i > 0 && <span className={styles.plus}>+</span>}
          <kbd className={styles.kbd}>{keyLabel(key, t)}</kbd>
        </Fragment>
      ))}
    </span>
  )
}

function keyLabel(key: ShortcutKey, t: (k: string) => string): string {
  return key in NAMED_KEYS ? t(NAMED_KEYS[key as keyof typeof NAMED_KEYS]) : key
}
