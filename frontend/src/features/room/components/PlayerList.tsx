import { type ReactNode, useEffect, useId, useRef, useState } from 'react'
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
  onAddBot?: (trigger: HTMLElement) => void
  /** Room tools, shown on the same row as the heading. */
  toolbar?: ReactNode
}

/** Columns for the seat grid: a 2x2 table for four, rows of three for five or six. */
function seatColumns(seats: number): number {
  if (seats <= 2) return 2
  if (seats === 3) return 3
  if (seats === 4) return 2
  if (seats <= 6) return 3
  return 4
}

function initials(name: string): string {
  return (
    name
      .replace(/[^\p{L}\p{N}]/gu, '')
      .slice(0, 2)
      .toUpperCase() || '?'
  )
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
  toolbar,
}: PlayerListProps) {
  const { t } = useTranslation()
  const toast = useToast()
  const presenceMap = useRoomStore(s => s.presenceMap)
  const [openDropdownId, setOpenDropdownId] = useState<string | null>(null)
  const dropdownRef = useRef<HTMLDivElement>(null)
  const headingId = useId()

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
    <section className={styles.playersSection} aria-labelledby={headingId}>
      <div className={styles.tableBar}>
        <h2 id={headingId} className={styles.sectionTitle} {...testId('player-count')}>
          {t('room.playersCount', { current: players.length, max: maxPlayers })}
        </h2>
        {toolbar}
      </div>

      <div className={styles.table}>
        {/* Players joining and leaving are announced. */}
        {/* role keeps list semantics in Safari, which drops them with list-style: none. */}
        <ol
          className={styles.seatGrid}
          // biome-ignore lint/a11y/noRedundantRoles: see above
          role='list'
          aria-live='polite'
          data-cols={seatColumns(maxPlayers)}
          data-rows={Math.ceil(maxPlayers / seatColumns(maxPlayers))}
          {...testId('seat-grid')}
        >
          {players.map((p, seatIndex) => {
            const isSelf = p.id === currentPlayerId
            const isDropdownOpen = openDropdownId === p.id
            const isMuted = mutedIds.has(p.id)
            const online = presenceMap[p.id] ?? false

            return (
              <li
                key={p.id}
                className={styles.seat}
                data-self={isSelf || undefined}
                data-bot={p.is_bot || undefined}
                data-menu-open={isDropdownOpen || undefined}
                {...testId(p.is_bot ? `bot-row-${p.id}` : `player-row-${p.id}`)}
              >
                {/* The ordered list already conveys the seat number. */}
                <span className={styles.seatNumber} aria-hidden='true'>
                  {seatIndex + 1}
                </span>

                <span className={styles.avatarWrap}>
                  {p.is_bot ? (
                    <span className={styles.avatar} role='img' aria-label={t('room.bot')}>
                      {BotGlyph}
                    </span>
                  ) : p.avatar_url ? (
                    <img src={p.avatar_url} alt='' className={styles.avatar} />
                  ) : (
                    <span className={styles.avatar} aria-hidden='true'>
                      {initials(p.username)}
                    </span>
                  )}
                  {!p.is_bot && (
                    <span
                      className={styles.presenceDot}
                      data-online={String(online)}
                      role='img'
                      aria-label={online ? t('friends.online') : t('friends.offline')}
                      {...testId(`presence-dot-${p.id}`)}
                    />
                  )}
                </span>

                <div className={styles.seatInfo}>
                  {!isSelf && !p.is_bot ? (
                    <div
                      className={styles.playerNameWrapper}
                      ref={isDropdownOpen ? dropdownRef : null}
                    >
                      <button
                        type='button'
                        className={styles.playerNameBtn}
                        onClick={() => setOpenDropdownId(isDropdownOpen ? null : p.id)}
                        title={t('room.optionsFor', { name: p.username })}
                        aria-haspopup='menu'
                        aria-expanded={isDropdownOpen}
                      >
                        <span className={styles.playerNameText}>{p.username}</span>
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
                        <svg
                          aria-hidden='true'
                          className={styles.caret}
                          width='10'
                          height='10'
                          viewBox='0 0 24 24'
                          fill='none'
                          stroke='currentColor'
                          strokeWidth='2.5'
                        >
                          <path d='M6 9l6 6 6-6' />
                        </svg>
                      </button>

                      {isDropdownOpen && (
                        <PlayerDropdown
                          target={p}
                          isMuted={isMuted}
                          onClose={() => setOpenDropdownId(null)}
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

                  <div className={styles.seatTags}>
                    {p.id === ownerId && (
                      <span className='badge badge-amber' {...testId('host-badge')}>
                        {t('room.host')}
                      </span>
                    )}
                    {isSelf && <span className='badge badge-muted'>{t('common.you')}</span>}
                    {p.is_bot && <span className='badge badge-muted'>{t('room.bot')}</span>}
                  </div>
                </div>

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
              className={`${styles.seat} ${styles.empty}`}
              {...testId(`empty-seat-${i}`)}
            >
              <span className={styles.seatNumber} aria-hidden='true'>
                {players.length + i + 1}
              </span>
              <span className={styles.avatarWrap} aria-hidden='true'>
                <span className={styles.emptySlot}>+</span>
              </span>
              <div className={styles.seatInfo}>
                <span className={styles.waitingText}>{t('room.waitingForPlayer')}</span>
                {onAddBot && (
                  <button
                    type='button'
                    className={`btn btn-ghost btn-sm ${styles.seatAddBot}`}
                    onClick={e => onAddBot(e.currentTarget)}
                    aria-label={t('room.addBotToSeat', { n: players.length + i + 1 })}
                    {...testId(`empty-seat-add-bot-${i}`)}
                  >
                    {t('room.addBot')}
                  </button>
                )}
              </div>
            </li>
          ))}
        </ol>

        {spectatorCount > 0 && (
          <p className={styles.spectatorCount} {...testId('spectator-count')}>
            {EyeGlyph}
            {t('room.spectatorCount', { count: spectatorCount })}
          </p>
        )}
      </div>
    </section>
  )
}

const EyeGlyph = (
  <svg
    aria-hidden='true'
    width='14'
    height='14'
    viewBox='0 0 24 24'
    fill='none'
    stroke='currentColor'
    strokeWidth='1.6'
  >
    <path d='M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z' />
    <circle cx='12' cy='12' r='3' />
  </svg>
)

const BotGlyph = (
  <svg
    aria-hidden='true'
    width='24'
    height='24'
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
