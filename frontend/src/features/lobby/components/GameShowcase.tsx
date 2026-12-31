import {
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
  useId,
  useRef,
  useState,
} from 'react'
import { useTranslation } from 'react-i18next'
import { GAME_LOBBY_PREVIEWS, type LobbyPreviewVariant } from '@/games/registry'
import type { GameInfo } from '@/lib/schema-generated.zod'
import { Icon } from '@/ui/icons'
import { formatGamePlayerCount } from '@/utils/playerCount'
import { testId } from '@/utils/testId'
import { GAME_SHOWCASE, RANKED_GAME_ID } from '../gameShowcase'
import styles from './GameShowcase.module.css'

interface Props {
  games: GameInfo[]
  selectedId: string
  onSelect: (id: string) => void
  /** Actions for the selected game (create room, ranked queue, join by code). */
  children: ReactNode
}

/**
 * The lobby's game picker: a featured stage for the selected game (a vignette
 * of its table, pitch, facts and actions) above a row of game tiles.
 *
 * Built as a tabbed carousel: the tiles are a tablist (arrow keys, Home and
 * End move between games), the stage is the slide they control, and the
 * previous and next buttons step through the same list. Nothing rotates on
 * its own.
 */
export function GameShowcase({ games, selectedId, onSelect, children }: Props) {
  const { t } = useTranslation()
  const baseId = useId()
  const tabRefs = useRef(new Map<string, HTMLButtonElement>())
  // Set only by the previous and next buttons: a selected tab announces itself.
  const [announcement, setAnnouncement] = useState('')

  const index = Math.max(
    0,
    games.findIndex(g => g.id === selectedId),
  )
  const game = games[index]

  if (!game) {
    return <div className={styles.stageBare}>{children}</div>
  }

  const tabId = (id: string) => `${baseId}-tab-${id}`
  const panelId = `${baseId}-panel`
  const nameOf = (g: GameInfo) => t(`lobby.gameNames.${g.id}`, { defaultValue: g.name })
  const step = (delta: number) => {
    const target = (index + delta + games.length) % games.length
    const next = games[target]
    onSelect(next.id)
    setAnnouncement(
      t('lobby.showcase.position', {
        index: target + 1,
        count: games.length,
        name: nameOf(next),
      }),
    )
    // On narrow screens the tile row scrolls: keep the new game's tile in view.
    tabRefs.current.get(next.id)?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
  }

  const select = (id: string) => {
    setAnnouncement('')
    onSelect(id)
  }

  const onTabKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const last = games.length - 1
    const target =
      e.key === 'ArrowRight'
        ? (index + 1) % games.length
        : e.key === 'ArrowLeft'
          ? (index - 1 + games.length) % games.length
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? last
              : -1
    if (target < 0) return
    e.preventDefault()
    const id = games[target].id
    select(id)
    tabRefs.current.get(id)?.focus()
  }

  const info = GAME_SHOWCASE[game.id]
  const pitch = t(`lobby.showcase.pitch.${game.id}`, { defaultValue: '' })

  return (
    <section
      className={styles.showcase}
      aria-roledescription={t('lobby.showcase.carousel')}
      aria-label={t('lobby.showcase.label')}
      {...testId('game-showcase')}
    >
      <div
        id={panelId}
        className={styles.stage}
        role='tabpanel'
        aria-roledescription={t('lobby.showcase.slide')}
        aria-labelledby={tabId(game.id)}
        data-game={game.id}
        {...testId('showcase-stage')}
      >
        <div className={styles.scene}>
          <Preview key={game.id} game={game} variant='hero' />
          {games.length > 1 && (
            <>
              <button
                type='button'
                className={styles.navBtn}
                data-dir='prev'
                onClick={() => step(-1)}
                aria-label={t('lobby.showcase.previous')}
                aria-controls={panelId}
                {...testId('showcase-prev')}
              >
                <Icon name='chevron-left' size='sm' />
              </button>
              <button
                type='button'
                className={styles.navBtn}
                data-dir='next'
                onClick={() => step(1)}
                aria-label={t('lobby.showcase.next')}
                aria-controls={panelId}
                {...testId('showcase-next')}
              >
                <Icon name='chevron-right' size='sm' />
              </button>
            </>
          )}
        </div>

        <div className={styles.info}>
          <h3 className={styles.name} {...testId('showcase-name')}>
            {nameOf(game)}
          </h3>
          {pitch && <p className={styles.pitch}>{pitch}</p>}
          <ul className={styles.facts}>
            <li className={styles.fact}>
              <Icon name='users' size='sm' className={styles.factIcon} />
              {formatGamePlayerCount(t, game)}
            </li>
            {info?.minutes && (
              <li className={styles.fact}>
                <Icon name='clock' size='sm' className={styles.factIcon} />
                {t('lobby.showcase.minutes', { min: info.minutes[0], max: info.minutes[1] })}
              </li>
            )}
          </ul>
          <Badges game={game} />
          <div className={styles.actions}>{children}</div>
        </div>
      </div>

      {/* Announces the new game after the previous or next button. */}
      <p className={styles.srOnly} aria-live='polite'>
        {announcement}
      </p>

      <div
        className={styles.picker}
        role='tablist'
        aria-label={t('lobby.showcase.pickerLabel')}
        onKeyDown={onTabKeyDown}
        style={{ '--count': games.length } as CSSProperties}
      >
        {games.map(g => {
          const selected = g.id === game.id
          return (
            <button
              type='button'
              key={g.id}
              id={tabId(g.id)}
              ref={el => {
                if (el) tabRefs.current.set(g.id, el)
                else tabRefs.current.delete(g.id)
              }}
              role='tab'
              aria-selected={selected}
              aria-controls={panelId}
              tabIndex={selected ? 0 : -1}
              className={styles.tile}
              data-game={g.id}
              onClick={() => select(g.id)}
              {...testId(`game-option-${g.id}`)}
            >
              <span className={styles.tileScene}>
                <Preview game={g} variant='thumb' />
              </span>
              <span className={styles.tileText}>
                <span className={styles.tileName}>{nameOf(g)}</span>
                <span className={styles.tileMeta}>{formatGamePlayerCount(t, g)}</span>
              </span>
            </button>
          )
        })}
      </div>
    </section>
  )
}

function Badges({ game }: { game: GameInfo }) {
  const { t } = useTranslation()
  const modes = GAME_SHOWCASE[game.id]?.modes ?? []
  const ranked = game.id === RANKED_GAME_ID
  if (!ranked && !game.cooperative && !game.solo && modes.length === 0) return null
  return (
    <ul className={styles.badges} aria-label={t('lobby.showcase.badgesLabel')}>
      {ranked && (
        <li className={styles.badge} data-kind='ranked' {...testId('showcase-badge-ranked')}>
          {t('lobby.showcase.ranked')}
        </li>
      )}
      {game.cooperative && (
        <li className={styles.badge} data-kind='coop' {...testId('showcase-badge-coop')}>
          {t('lobby.showcase.coop')}
        </li>
      )}
      {game.solo && (
        <li className={styles.badge} data-kind='solo' {...testId('showcase-badge-solo')}>
          {t('lobby.showcase.solo')}
        </li>
      )}
      {modes.map(m => (
        <li key={m} className={styles.badge} data-kind='mode'>
          {t(`lobby.showcase.modes.${m}`)}
        </li>
      ))}
    </ul>
  )
}

/** The game's own vignette, or its initial on the stage when it has none. */
function Preview({ game, variant }: { game: GameInfo; variant: LobbyPreviewVariant }) {
  const { t } = useTranslation()
  const Vignette = GAME_LOBBY_PREVIEWS[game.id]
  return (
    <span className={styles.preview} aria-hidden='true'>
      {Vignette ? (
        <Vignette variant={variant} />
      ) : (
        <span className={styles.monogram}>
          {t(`lobby.gameNames.${game.id}`, { defaultValue: game.name }).charAt(0)}
        </span>
      )}
    </span>
  )
}
