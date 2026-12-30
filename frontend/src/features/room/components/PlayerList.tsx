import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { friends } from '@/features/friends/api'
import { mutes } from '@/features/room/api'
import type { RoomPlayer } from '@/lib/schema-generated.zod'
import { useRoomStore } from '@/stores/roomStore'
import { useAppStore } from '@/stores/store'
import { useToast } from '@/ui/Toast'
import { catchToAppError, error, ok } from '@/utils/errors'
import { testId } from '@/utils/testId'
import styles from '../Room.module.css'
import { PlayerDropdown } from './PlayerDropdown'

interface PlayerListProps {
  players: RoomPlayer[]
  maxPlayers: number
  ownerId: string | null
  currentPlayerId: string
  isOwner: boolean
  mutedIds: Set<string>
  spectatorCount: number
  removingBotId: string | null
  onMute: (id: string) => void
  onUnmute: (id: string) => void
  onRemoveBot: (id: string) => void
  /** When set, empty seats offer a shortcut to the add-bot panel (host only). */
  onAddBot?: () => void
}

export function PlayerList({
  players,
  maxPlayers,
  ownerId,
  currentPlayerId,
  isOwner,
  mutedIds,
  spectatorCount,
  removingBotId,
  onMute,
  onUnmute,
  onRemoveBot,
  onAddBot,
}: PlayerListProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const presenceMap = useRoomStore(s => s.presenceMap)
  const [openDropdownId, setOpenDropdownId] = useState<string | null>(null)
  const dropdownRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    function onPointerDown(e: PointerEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setOpenDropdownId(null)
      }
    }
    document.addEventListener('pointerdown', onPointerDown)
    return () => document.removeEventListener('pointerdown', onPointerDown)
  }, [])

  async function handleBlock(targetId: string) {
    const [err] = await mutes
      .mute(currentPlayerId, targetId)
      .then(() => ok(null))
      .catch(e => error(catchToAppError(e)))
    if (err) {
      toast.showError(err)
    }
    setOpenDropdownId(null)
  }

  async function handleUnblock(targetId: string) {
    const [err] = await mutes
      .unmute(currentPlayerId, targetId)
      .then(() => ok(null))
      .catch(e => error(catchToAppError(e)))
    if (err) {
      toast.showError(err)
    }
    setOpenDropdownId(null)
  }

  return (
    <section className={styles.playersSection}>
      <h2 className={styles.sectionTitle} {...testId('player-count')}>
        {t('room.playersCount', { current: players.length, max: maxPlayers })}
      </h2>
      {/* Players joining and leaving are announced. */}
      {/* role keeps list semantics in Safari, which drops them with list-style: none. */}
      {/* biome-ignore lint/a11y/noRedundantRoles: see above */}
      <ol className={styles.playerList} role='list' aria-live='polite'>
        {players.map((p, seatIndex) => {
          const isSelf = p.id === currentPlayerId
          const isDropdownOpen = openDropdownId === p.id
          const isMuted = mutedIds.has(p.id)

          return (
            <li
              key={p.id}
              className={styles.playerRow}
              data-self={isSelf || undefined}
              {...testId(p.is_bot ? `bot-row-${p.id}` : `player-row-${p.id}`)}
            >
              {/* The ordered list already conveys the seat number. */}
              <span className={styles.seatNumber} aria-hidden='true'>
                {seatIndex + 1}
              </span>
              {p.is_bot ? (
                <span className={styles.botMark} role='img' aria-label={t('room.bot')}>
                  {BotGlyph}
                </span>
              ) : (
                <span
                  className={styles.presenceDot}
                  data-online={String(presenceMap[p.id] ?? false)}
                  role='img'
                  aria-label={presenceMap[p.id] ? t('friends.online') : t('friends.offline')}
                  {...testId(`presence-dot-${p.id}`)}
                />
              )}
              {p.avatar_url && <img src={p.avatar_url} alt='' className={styles.avatar} />}

              {!isSelf && !p.is_bot ? (
                <div className={styles.playerNameWrapper} ref={isDropdownOpen ? dropdownRef : null}>
                  <button
                    type='button'
                    className={styles.playerNameBtn}
                    onClick={() => setOpenDropdownId(isDropdownOpen ? null : p.id)}
                    title={t('room.optionsFor', { name: p.username })}
                    aria-haspopup='menu'
                    aria-expanded={isDropdownOpen}
                  >
                    {p.username}
                    {isMuted && (
                      <span
                        className={styles.mutedIndicator}
                        title={t('room.locallyMuted')}
                        role='img'
                        aria-label={t('room.locallyMuted')}
                      >
                        🔇
                      </span>
                    )}
                  </button>

                  {isDropdownOpen && (
                    <PlayerDropdown
                      target={p}
                      isMuted={isMuted}
                      onMute={() => {
                        onMute(p.id)
                        setOpenDropdownId(null)
                      }}
                      onUnmute={() => {
                        onUnmute(p.id)
                        setOpenDropdownId(null)
                      }}
                      onBlock={() => handleBlock(p.id)}
                      onUnblock={() => handleUnblock(p.id)}
                      onAddFriend={async () => {
                        const [err] = await friends
                          .sendRequest(currentPlayerId, p.id)
                          .then(() => ok(null))
                          .catch(e => error(catchToAppError(e)))
                        if (err) {
                          toast.showError(err)
                        } else {
                          toast.showInfo('Friend request sent!')
                        }
                        setOpenDropdownId(null)
                      }}
                      onSendDM={() => {
                        useAppStore.getState().setDmTarget(p.id)
                        setOpenDropdownId(null)
                      }}
                    />
                  )}
                </div>
              ) : (
                <span className={styles.playerName}>{p.username}</span>
              )}

              {p.id === ownerId && <span className='badge badge-amber'>{t('room.host')}</span>}
              {isSelf && <span className='badge badge-muted'>{t('common.you')}</span>}
              {isOwner && p.is_bot && (
                <button
                  type='button'
                  {...testId(`remove-bot-btn-${p.id}`)}
                  className={styles.removeBotBtn}
                  disabled={removingBotId === p.id}
                  onClick={() => onRemoveBot(p.id)}
                  title={t('room.removeBotNamed', { name: p.username })}
                  aria-label={t('room.removeBotNamed', { name: p.username })}
                >
                  <svg
                    aria-hidden='true'
                    width='14'
                    height='14'
                    viewBox='0 0 24 24'
                    fill='none'
                    stroke='currentColor'
                    strokeWidth='2'
                    strokeLinecap='round'
                  >
                    <path d='M6 6l12 12M18 6L6 18' />
                  </svg>
                </button>
              )}
            </li>
          )
        })}
        {Array.from({ length: Math.max(0, maxPlayers - players.length) }).map((_, i) => (
          <li
            // biome-ignore lint/suspicious/noArrayIndexKey: empty seats are positional
            key={i}
            className={`${styles.playerRow} ${styles.empty}`}
            {...testId(`empty-seat-${i}`)}
          >
            <span className={styles.seatNumber} aria-hidden='true'>
              {players.length + i + 1}
            </span>
            <span className={styles.emptySlot} aria-hidden='true' />
            <span className={styles.waitingText}>{t('room.waitingForPlayer')}</span>
            {onAddBot && (
              <button
                type='button'
                className='btn btn-ghost btn-sm'
                onClick={onAddBot}
                aria-label={t('room.addBotToSeat', { n: players.length + i + 1 })}
                {...testId(`empty-seat-add-bot-${i}`)}
              >
                {t('room.addBot')}
              </button>
            )}
          </li>
        ))}
      </ol>

      {spectatorCount > 0 && (
        <p className={styles.spectatorCount} {...testId('spectator-count')}>
          {t('room.spectatorCount', { count: spectatorCount })}
        </p>
      )}
    </section>
  )
}

const BotGlyph = (
  <svg
    aria-hidden='true'
    width='14'
    height='14'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='1.6'
  >
    <rect x='4' y='8' width='16' height='11' rx='2' />
    <circle cx='9' cy='13.5' r='1.3' />
    <circle cx='15' cy='13.5' r='1.3' />
    <path d='M12 4v4' />
  </svg>
)
