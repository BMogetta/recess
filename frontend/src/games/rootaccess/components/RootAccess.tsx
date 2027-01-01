import type { TFunction } from 'i18next'
import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useTranslation } from 'react-i18next'
import { useGameTopBarSlot } from '@/features/game/top-bar-slot'
import { useGameSettingValue } from '@/hooks/useGameSetting'
import { playSound } from '@/lib/sfx'
import { useRoomStore } from '@/stores/roomStore'
import { type Announcement, SeatAnnouncements } from '@/ui/announcements'
import { type AvatarSpec, avatarFromList } from '@/ui/avatar'
import { Card, CardPile, CardTable, OpponentHand } from '@/ui/cards'
import { Icon } from '@/ui/icons'
import { GameTable } from '@/ui/layout'
import { ModalOverlay } from '@/ui/ModalOverlay'
import { RevealDialog, useRevealQueue } from '@/ui/reveal'
import { SeatTarget, SeatTargetingProvider, type SeatTargetOption, soleTarget } from '@/ui/seats'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
import { testId } from '@/utils/testId'
import { ROOT_ACCESS_HOTKEYS } from '../shortcuts'
import { CARD_META, type CardName } from './CardDisplay'
import { CardFace } from './CardFace'
import { CentralDiscard } from './CentralDiscard'
import { DebuggerModal } from './DebuggerModal'
import { HandDisplay } from './HandDisplay'
import { debuggerResolvePayload, playCardPayload } from './moves'
import { PingGuess } from './PingGuess'
import { PlayerBoard } from './PlayerBoard'
import styles from './RootAccess.module.css'
import { RoundSummary } from './RoundSummary'
import { rootAccessSounds } from './sounds'
import { CIRCUIT_BOARD } from './tableMaterial'
import { tokensToWinFor } from './tokens'
import { DECK_ANCHOR, type DiscardItem, handAnchor, useRootAccessCardIds } from './useCardIds'

// ---------------------------------------------------------------------------
// State shape mirroring the backend Root Access engine (filtered view).
// ---------------------------------------------------------------------------

/** @package */
export interface RootAccessDiscardEntry {
  player_id: string
  card: string
}

/** @package */
export interface RootAccessState {
  round: number
  phase: 'playing' | 'debugger_pending' | 'round_over' | 'game_over'
  players: string[]
  tokens: Record<string, number>
  /** Access Tokens needed to win, set by the engine from the player count. */
  tokens_to_win?: number
  eliminated: string[]
  protected: string[]
  backdoor_played_by: string[]
  discard_piles: Record<string, string[]>
  /**
   * Global chronological discard order (oldest first).
   * Populated by the backend in phase 2; absent means UI falls back to per-player piles.
   */
  discard_order?: RootAccessDiscardEntry[]
  set_aside_visible: string[]
  /** Hidden during play: entries are blank, only the length is meaningful. */
  deck: string[]
  /** Cards left in the deck. Preferred over deck.length when present. */
  deck_count?: number
  /** Cards each player holds. Opponent hands are filtered, so this is the
   * only way to know their size. Absent from older servers. */
  hand_counts?: Record<string, number>
  hands: Record<string, string[]>
  /**
   * Winner of the most recently completed round. Persists across round
   * transitions so the client can render a round summary during the hand-off
   * to the new round. Null until the first round ends.
   */
  round_winner_id: string | null
  /** Snapshot of backdoor_played_by at round end, for the round summary UI. */
  last_round_backdoor_bonus_by?: string[]
  game_winner_id: string | null
  debugger_choices?: string[]
  /** The Sniffer result addressed to the viewer. Dropped on the next move. */
  private_reveals?: Record<string, string>
  /** Public facts of the latest card played. Absent from older servers. */
  last_play?: RootAccessLastPlay
}

/** @package */
export interface RootAccessLastPlay {
  round: number
  /** Position of the card in that round's discard order. */
  index: number
  player_id: string
  card: string
  target_player_id?: string
  /** The card a Ping named, said out loud. */
  guess?: string
}

/**
 * The latest play said out loud at the table, as a line beside the player's
 * seat: a Ping's guess. Empty when the latest play declared nothing.
 * @package
 */
export function pingAnnouncements(
  state: RootAccessState,
  t: TFunction,
  name: (id: string) => string,
  localPlayerId: string,
): Announcement[] {
  const play = state.last_play
  if (play?.card !== 'ping' || !play.guess || !play.target_player_id) return []
  const target =
    play.target_player_id === localPlayerId ? t('game.announce.you') : name(play.target_player_id)
  return [
    {
      key: `${play.round}:${play.index}`,
      playerId: play.player_id,
      name: name(play.player_id),
      text: t('rootaccess.announce.ping', {
        target,
        card: CARD_META[play.guess as CardName]?.label ?? play.guess,
      }),
    },
  ]
}

/** A Sniffer result the local player has not closed yet. @package */
export interface SnifferReveal {
  key: string
  card: CardName
  /** Whose card it was; null when the server did not say. */
  targetId: string | null
}

/**
 * The Sniffer result the state carries for the viewer, with an identity that
 * stays the same while the same reveal is seen again.
 * @package
 */
export function snifferRevealOf(state: RootAccessState, viewerId: string): SnifferReveal | null {
  const card = state.private_reveals?.[viewerId]
  if (!card) return null
  const play = state.last_play
  if (play?.player_id === viewerId && play.card === 'sniffer') {
    return {
      key: `${play.round}:${play.index}`,
      card: card as CardName,
      targetId: play.target_player_id ?? null,
    }
  }
  // Older servers send no last_play: the round and pile size still tell
  // one reveal from the next.
  const discards = state.discard_order?.length ?? Object.values(state.discard_piles).flat().length
  return { key: `${state.round}:${discards}`, card: card as CardName, targetId: null }
}

// ---------------------------------------------------------------------------
// Cards that require a target player.
// ---------------------------------------------------------------------------

const CARDS_REQUIRING_TARGET: CardName[] = ['ping', 'sniffer', 'buffer_overflow', 'swap']

type TargetCard = 'ping' | 'sniffer' | 'buffer_overflow' | 'swap' | 'reboot'

/** A seat's name while a card waits for its target: the action in words. */
const TARGET_ACTION_KEYS: Record<TargetCard, string> = {
  ping: 'rootaccess.targetAction.ping',
  sniffer: 'rootaccess.targetAction.sniffer',
  buffer_overflow: 'rootaccess.targetAction.buffer_overflow',
  swap: 'rootaccess.targetAction.swap',
  reboot: 'rootaccess.targetAction.reboot',
}

function requiresTarget(card: CardName): boolean {
  return CARDS_REQUIRING_TARGET.includes(card)
}

function canTargetSelf(card: CardName): boolean {
  return card === 'reboot'
}

// ---------------------------------------------------------------------------
// Encrypted Key blocking — which cards cannot be played when Encrypted Key is in hand.
// ---------------------------------------------------------------------------

function getBlockedCards(hand: CardName[]): CardName[] {
  if (!hand.includes('encrypted_key')) return []
  const hasSwapOrReboot = hand.includes('swap') || hand.includes('reboot')
  if (!hasSwapOrReboot) return []
  return hand.filter(c => c !== 'encrypted_key')
}

interface PlayerInfo {
  id: string
  username: string
  is_bot?: boolean
  bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
  /** From the room's player list; null when it carried none. */
  avatar?: AvatarSpec | null
}

/** Anchor and drop-target name of the central discard pile. */
const DISCARD_ANCHOR = 'ra:discard'

/** Fallback: how long an optimistic play waits when no outcome ever arrives. */
const PENDING_TIMEOUT_MS = 5000

interface PendingPlay {
  id: string
  card: CardName
}

interface Props {
  state: RootAccessState
  currentPlayerId: string
  localPlayerId: string
  /** May return a promise of whether the server accepted the move. */
  onMove: (payload: Record<string, unknown>) => Promise<boolean> | undefined
  disabled: boolean
  isOver: boolean
  players?: PlayerInfo[]
}

// ---------------------------------------------------------------------------
// Component
// ---------------------------------------------------------------------------

/** @package */
export function RootAccess({
  state,
  currentPlayerId,
  localPlayerId,
  onMove,
  disabled,
  isOver,
  players = [],
}: Props) {
  const { t } = useTranslation()
  const presenceMap = useRoomStore(s => s.presenceMap)
  const topBarSlot = useGameTopBarSlot()
  // Player setting: send a play as soon as it is complete, without the
  // confirm step (the Play button or the confirm key).
  const playWithoutConfirmation = useGameSettingValue('rootaccess', 'play_without_confirmation')
  const [selectedCard, setSelectedCard] = useState<CardName | null>(null)
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [selectedTarget, setSelectedTarget] = useState<string | null>(null)
  const [selectedGuess, setSelectedGuess] = useState<CardName | null>(null)
  // The Ping guess popover beside the picked seat; closing it keeps the
  // pick, and activating the seat again reopens it.
  const [guessOpen, setGuessOpen] = useState(false)
  const [showRoundSummary, setShowRoundSummary] = useState(false)
  const [lastSeenRound, setLastSeenRound] = useState(state.round)
  const [showSetAside, setShowSetAside] = useState(false)

  // Optimistic play: the card is shown on the discard pile as soon as the
  // move is sent, and flies back if the server never confirms it.
  const [pending, setPending] = useState<PendingPlay | null>(null)

  // Show round summary when the round number advances. The engine applies the
  // round result (tokens, round_winner_id, last_round_backdoor_bonus_by) and
  // the next-round deal atomically in a single ApplyMove, so the client uses
  // the round delta as the trigger rather than a discrete "round_over" phase.
  useEffect(() => {
    if (state.round > lastSeenRound) {
      playSound(rootAccessSounds, 'round_end')
      playSound(rootAccessSounds, 'shuffle')
      setShowRoundSummary(true)
      setLastSeenRound(state.round)
    }
  }, [state.round, lastSeenRound])

  // Reset selection whenever the active player changes, so stale picks from
  // a previous turn/round don't carry over to the next "Play <card>" button.
  // biome-ignore lint/correctness/useExhaustiveDependencies: reset is keyed on the turn change only
  useEffect(() => {
    clearSelection()
  }, [currentPlayerId])

  const localHand = (state.hands[localPlayerId] ?? []) as CardName[]
  // Spectators are not seated: no hand and no local player strip.
  const isSpectator = !state.players.includes(localPlayerId)
  const discardItems: DiscardItem[] = (state.discard_order ??
    Object.entries(state.discard_piles).flatMap(([player_id, cards]) =>
      cards.map(card => ({ player_id, card })),
    )) as DiscardItem[]
  const cardIds = useRootAccessCardIds(localHand, discardItems, localPlayerId, pending?.id ?? null)
  const deckCount = state.deck_count ?? state.deck.length

  // Clear the optimistic play once the server state moves on.
  const serverKey = `${localHand.join(',')}|${discardItems.length}|${state.round}`
  // biome-ignore lint/correctness/useExhaustiveDependencies: serverKey is the trigger
  useEffect(() => {
    setPending(null)
  }, [serverKey])

  // An accepted move keeps the card on the pile (hand locked) until the WS
  // state arrives; a rejected one flies back as soon as onMove reports it.
  // This timeout is only the fallback for a response that never comes.
  useEffect(() => {
    if (!pending) return
    const timer = window.setTimeout(() => setPending(null), PENDING_TIMEOUT_MS)
    return () => window.clearTimeout(timer)
  }, [pending])

  const isMyTurn = currentPlayerId === localPlayerId && !disabled && !isOver
  const blockedCards = getBlockedCards(localHand)
  const target = state.tokens_to_win ?? tokensToWinFor(state.players.length)

  // Track hand size for card deal/draw SFX.
  // On mount, if we already have cards, play a deal SFX (initial hand). Subsequent
  // growth in hand size means a card was drawn — play the draw SFX (timed to match
  // the staggered card entry animation in HandDisplay so the sound lands with the
  // second card appearing).
  const prevHandSize = useRef(0)
  useEffect(() => {
    if (prevHandSize.current === 0 && localHand.length > 0) {
      playSound(rootAccessSounds, 'deal')
      if (localHand.length > 1) {
        const cancel = playSound(rootAccessSounds, 'draw', { delayMs: 350 })
        prevHandSize.current = localHand.length
        return cancel
      }
    } else if (localHand.length > prevHandSize.current) {
      playSound(rootAccessSounds, 'draw')
    }
    prevHandSize.current = localHand.length
  }, [localHand.length])

  // An opponent's card reaching the discard pile. The local player's own
  // plays already sounded when they were sent.
  const prevDiscard = useRef({ count: discardItems.length, round: state.round })
  // biome-ignore lint/correctness/useExhaustiveDependencies: keyed on the pile and the round
  useEffect(() => {
    const prev = prevDiscard.current
    // A new round starts a fresh pile: everything on it is new.
    const from = state.round !== prev.round ? 0 : prev.count
    const added = discardItems.slice(from)
    if (added.some(d => d.player_id !== localPlayerId)) playSound(rootAccessSounds, 'discard')
    prevDiscard.current = { count: discardItems.length, round: state.round }
  }, [discardItems.length, state.round])

  // The Debugger's extra cards arriving for the local player to choose from
  // (not on a reload while they are already up).
  const debuggerOpen =
    state.phase === 'debugger_pending' &&
    currentPlayerId === localPlayerId &&
    (state.debugger_choices?.length ?? 0) > 0
  const prevDebuggerOpen = useRef(debuggerOpen)
  useEffect(() => {
    if (debuggerOpen && !prevDebuggerOpen.current) playSound(rootAccessSounds, 'debugger_pull')
    prevDebuggerOpen.current = debuggerOpen
  }, [debuggerOpen])

  // Track eliminations for SFX.
  const prevEliminated = useRef(state.eliminated.length)
  useEffect(() => {
    if (state.eliminated.length > prevEliminated.current) {
      playSound(rootAccessSounds, 'elimination')
    }
    prevEliminated.current = state.eliminated.length
  }, [state.eliminated.length])

  // Token gain SFX — only for the local player to avoid end-of-round cacophony.
  const localTokens = state.tokens[localPlayerId] ?? 0
  const prevLocalTokens = useRef(localTokens)
  useEffect(() => {
    if (localTokens > prevLocalTokens.current) {
      playSound(rootAccessSounds, 'token_gain')
    }
    prevLocalTokens.current = localTokens
  }, [localTokens])

  function getUsername(id: string): string {
    return players.find(p => p.id === id)?.username ?? id.slice(0, 8)
  }

  const opponents = state.players
    .filter(id => id !== localPlayerId)
    .map(id => ({ id, username: getUsername(id) }))

  function opponentHandSize(id: string): number {
    if (state.eliminated.includes(id)) return 0
    const counted = state.hand_counts?.[id]
    if (typeof counted === 'number') return counted
    const reported = state.hands[id]?.length
    if (reported && reported > 0) return reported
    // Older servers send neither counts nor opponent cards. Between turns a
    // player holds one card; on their turn they have drawn a second.
    return id === currentPlayerId && state.phase === 'playing' && !isOver ? 2 : 1
  }

  // A target-requiring card resolves as a no-op when every opponent is
  // firewalled or eliminated. In that case no seat is picked and the play
  // button submits at once: the server accepts the move with no
  // target_player_id (and, for Ping, no guess).
  const hasValidTargets = opponents.some(
    o => !state.eliminated.includes(o.id) && !state.protected.includes(o.id),
  )

  const needsTarget = selectedCard
    ? (requiresTarget(selectedCard) || canTargetSelf(selectedCard)) && hasValidTargets
    : false

  /**
   * Every seat in the pick for `card`: opponents who can be targeted, the
   * ones who cannot (protected, eliminated) and the own seat when the card
   * can target its player.
   */
  function targetSeats(card: CardName): Record<string, SeatTargetOption> {
    const seats: Record<string, SeatTargetOption> = {}
    for (const id of state.players) {
      const name = getUsername(id)
      if (id === localPlayerId) {
        if (canTargetSelf(card) && !state.eliminated.includes(id)) {
          seats[id] = { available: true, label: t('rootaccess.rebootSelf') }
        }
      } else if (state.eliminated.includes(id)) {
        seats[id] = { available: false, reason: 'out', label: t('rootaccess.seatOut', { name }) }
      } else if (state.protected.includes(id)) {
        seats[id] = {
          available: false,
          reason: 'protected',
          label: t('rootaccess.seatProtected', { name }),
        }
      } else {
        const action = card as TargetCard
        seats[id] = { available: true, label: t(TARGET_ACTION_KEYS[action], { name }) }
      }
    }
    return seats
  }

  function clearSelection() {
    setSelectedCard(null)
    setSelectedId(null)
    setSelectedTarget(null)
    setSelectedGuess(null)
    setGuessOpen(false)
  }

  function isReadyFor(card: CardName | null, target: string | null, guess: CardName | null) {
    if (!card || !isMyTurn || pending) return false
    if (blockedCards.includes(card)) return false
    if (requiresTarget(card) && hasValidTargets) {
      if (!target) return false
      if (card === 'ping' && !guess) return false
    }
    return true
  }

  function isReadyToSubmit(): boolean {
    return isReadyFor(selectedCard, selectedTarget, selectedGuess)
  }

  function submit(
    card: CardName,
    id: string | null,
    target: string | null,
    guess: CardName | null,
  ) {
    playSound(rootAccessSounds, 'play')
    const payload = playCardPayload(card, target, guess)
    const playedId = id ?? cardIds.hand.find(e => e.data === card)?.id ?? null
    if (playedId) setPending({ id: playedId, card })
    clearSelection()
    const outcome = onMove(payload)
    // Rejected: fly the card back right away instead of waiting out the
    // fallback timeout (which only covers a lost response).
    if (outcome && playedId) {
      outcome.then(accepted => {
        if (!accepted) setPending(p => (p?.id === playedId ? null : p))
      })
    }
  }

  function handleSubmit() {
    if (!isReadyToSubmit() || !selectedCard) return
    submit(selectedCard, selectedId, selectedTarget, selectedGuess)
  }

  /** Selects a card; returns true when the play was already complete and sent. */
  function handleSelect(card: CardName, id: string): boolean {
    // With a single seat to pick (one opponent left and no self target),
    // it is picked already: the play button names it.
    const sole = pickerRequired(card) ? soleTarget(targetSeats(card)) : null
    // A play that is already complete goes out at once. A Ping with a seat to
    // pick still needs its guess, so it waits for the guess popover; a Ping
    // with no valid target has neither and is complete.
    if (
      playWithoutConfirmation &&
      (card !== 'ping' || !pickerRequired(card)) &&
      (!pickerRequired(card) || sole !== null) &&
      isReadyFor(card, sole, null)
    ) {
      submit(card, id, sole, null)
      return true
    }
    setSelectedCard(card)
    setSelectedId(id)
    setSelectedTarget(sole)
    setSelectedGuess(null)
    setGuessOpen(card === 'ping' && sole !== null)
    return false
  }

  function handlePickSeat(id: string) {
    if (selectedCard === 'ping') {
      setSelectedTarget(id)
      setGuessOpen(true)
      return
    }
    if (playWithoutConfirmation && selectedCard && isReadyFor(selectedCard, id, null)) {
      submit(selectedCard, selectedId, id, null)
      return
    }
    setSelectedTarget(current => (current === id ? null : id))
  }

  /** Whether a seat must be picked before this card can be played. */
  function pickerRequired(card: CardName): boolean {
    return (requiresTarget(card) || canTargetSelf(card)) && hasValidTargets
  }

  /**
   * Second activation of the selected card, or a drop on the pile. Returns
   * true when the card was played. Cards that take a target (Reboot
   * included, which would otherwise default to yourself) are only selected
   * until a seat is picked, so nothing is sent by accident.
   */
  function handleQuickPlay(card: CardName, id: string): boolean {
    const isSelected = card === selectedCard && id === selectedId
    if (pickerRequired(card)) {
      if (isSelected && selectedTarget && isReadyToSubmit()) {
        handleSubmit()
        return true
      }
      // With the setting on, a complete play is sent by the selection itself.
      if (!isSelected) return handleSelect(card, id)
      return false
    }
    if (isReadyFor(card, null, null)) {
      submit(card, id, null, null)
      return true
    }
    return false
  }

  function handleDebuggerConfirm(keep: CardName, returnCards: CardName[]) {
    onMove(debuggerResolvePayload(keep, returnCards))
  }

  // Confirm plays the selected card, like the overlay's play button.
  useGameHotkeys('rootaccess', [
    {
      hotkey: ROOT_ACCESS_HOTKEYS['rootaccess.confirm'],
      run: handleSubmit,
      enabled: isReadyToSubmit(),
    },
  ])

  // The server drops the reveal on the next move (a second later against a
  // bot), so it is captured on arrival and kept until the player closes it.
  const reveals = useRevealQueue(isSpectator ? null : snifferRevealOf(state, localPlayerId))
  const shownReveal = reveals.current

  const backdoorBonusRecipients = state.last_round_backdoor_bonus_by ?? []
  const roundSummaryPlayers = state.players.map(id => ({
    id,
    username: getUsername(id),
    tokens: state.tokens[id] ?? 0,
    tokensToWin: target,
    isWinner: id === state.round_winner_id,
    earnedBackdoorBonus: backdoorBonusRecipients.length === 1 && backdoorBonusRecipients[0] === id,
  }))

  const discardPilesTyped = state.discard_piles as Record<string, CardName[]>

  // Optimistic view: the pending card has left the hand and sits on the pile.
  const shownHand = pending ? cardIds.hand.filter(e => e.id !== pending.id) : cardIds.hand
  const shownDiscard =
    pending && !cardIds.discard.some(e => e.id === pending.id)
      ? [...cardIds.discard, { id: pending.id, data: pending.card }]
      : cardIds.discard

  // ---------------------------------------------------------------------------
  // Render
  // ---------------------------------------------------------------------------

  const topBarExtras = (
    <span className={styles.roundBadge}>{t('rootaccess.round', { n: state.round })}</span>
  )

  const setAside = (
    <div className={styles.setAsideSlot}>
      {state.set_aside_visible.length > 0 ? (
        <>
          {/* The button overlays the cards instead of wrapping them,
              so their printed text is not part of its name. */}
          <div className={styles.setAsideStack}>
            {state.set_aside_visible.slice(0, 3).map((card, i, arr) => {
              const t = i - (arr.length - 1) / 2
              return (
                <div
                  // biome-ignore lint/suspicious/noArrayIndexKey: set-aside cards are fixed for the round
                  key={`${card}-${i}`}
                  className={styles.setAsideLayer}
                  // Decorative: the button and the reveal modal expose these cards.
                  aria-hidden='true'
                  style={{
                    transform: `rotate(calc(${t} * var(--aside-fan))) translateX(calc(${t} * var(--aside-shift)))`,
                    zIndex: i,
                  }}
                >
                  <Card
                    size='sm'
                    front={
                      <div className={styles.setAsideFace}>
                        <CardFace card={card as CardName} />
                      </div>
                    }
                  />
                </div>
              )
            })}
            <button
              type='button'
              className={styles.setAsideButton}
              onClick={() => setShowSetAside(true)}
              aria-label={t('rootaccess.setAsideLabel')}
            />
          </div>
          <span className={styles.slotLabel}>{t('rootaccess.setAsideLabel')}</span>
        </>
      ) : (
        <>
          <div className={styles.setAsidePlaceholder} aria-hidden='true' />
          <span className={styles.slotLabel}>{t('rootaccess.setAsideLabel')}</span>
        </>
      )}
    </div>
  )

  const objects = (
    <div className={styles.objects}>
      <div className={styles.deckSlot}>
        <CardPile
          count={deckCount}
          faceDown={true}
          anchorName={DECK_ANCHOR}
          label={t('rootaccess.deckLabel', { count: deckCount })}
          size='sm'
        />
        <span className={styles.slotLabel}>{t('rootaccess.deck')}</span>
      </div>
      {setAside}
    </div>
  )

  const localPlate = isSpectator ? (
    <div className={styles.spectatorStrip} {...testId('spectator-strip')}>
      <span className={styles.spectatorDot} aria-hidden='true' />
      {t('game.spectating')}
    </div>
  ) : (
    <PlayerBoard
      playerId={localPlayerId}
      username={getUsername(localPlayerId)}
      avatar={avatarFromList(players.find(p => p.id === localPlayerId))}
      tokens={localTokens}
      tokensToWin={target}
      isEliminated={state.eliminated.includes(localPlayerId)}
      isProtected={state.protected.includes(localPlayerId)}
      hasPlayedBackdoor={state.backdoor_played_by.includes(localPlayerId)}
      isLocal={true}
      isCurrentTurn={currentPlayerId === localPlayerId}
    />
  )

  const targeting =
    isMyTurn && selectedCard && needsTarget && !pending
      ? {
          seats: targetSeats(selectedCard),
          selected: selectedTarget,
          onPick: handlePickSeat,
          followUp:
            selectedCard === 'ping' && selectedTarget && guessOpen
              ? {
                  label: t('rootaccess.guessCardOf', { name: getUsername(selectedTarget) }),
                  content: (
                    <PingGuess
                      selected={selectedGuess}
                      onGuess={card => {
                        if (
                          playWithoutConfirmation &&
                          isReadyFor(selectedCard, selectedTarget, card)
                        ) {
                          submit('ping', selectedId, selectedTarget, card)
                          return
                        }
                        setSelectedGuess(card)
                        setGuessOpen(false)
                      }}
                    />
                  ),
                  onClose: () => setGuessOpen(false),
                }
              : null,
        }
      : null

  const targetName = selectedTarget
    ? selectedTarget === localPlayerId
      ? t('game.announce.you')
      : getUsername(selectedTarget)
    : null
  let playLabel = selectedCard ? t('rootaccess.play', { card: selectedCard }) : ''
  if (selectedCard && targetName) {
    playLabel =
      selectedCard === 'ping' && selectedGuess
        ? t('rootaccess.playPing', {
            name: targetName,
            guess: CARD_META[selectedGuess]?.label ?? selectedGuess,
          })
        : t('rootaccess.playOn', { card: selectedCard, name: targetName })
  }

  return (
    <CardTable>
      <SeatTargetingProvider value={targeting}>
        <SeatAnnouncements items={pingAnnouncements(state, t, getUsername, localPlayerId)}>
          {topBarSlot && createPortal(topBarExtras, topBarSlot)}
          <GameTable
            tid='ra-root'
            material={CIRCUIT_BOARD}
            top={
              <div className={styles.opponents}>
                {opponents.map(({ id }) => {
                  const p = players.find(pl => pl.id === id)
                  const isBot = p?.is_bot ?? false
                  const isBotThinking = id === currentPlayerId && isBot && !isOver
                  // Presence dot only for human opponents: bots are always "there".
                  const isOnline = isBot ? undefined : (presenceMap[id] ?? false)
                  const handSize = opponentHandSize(id)
                  const eliminated = state.eliminated.includes(id)
                  return (
                    <div key={id} className={styles.oppSeat}>
                      <SeatTarget playerId={id}>
                        <PlayerBoard
                          playerId={id}
                          username={getUsername(id)}
                          avatar={avatarFromList(p)}
                          tokens={state.tokens[id] ?? 0}
                          tokensToWin={target}
                          isEliminated={eliminated}
                          isProtected={state.protected.includes(id)}
                          hasPlayedBackdoor={state.backdoor_played_by.includes(id)}
                          isLocal={false}
                          isCurrentTurn={id === currentPlayerId}
                          isBotThinking={isBotThinking}
                          isBot={isBot}
                          botProfile={p?.bot_profile}
                          isOnline={isOnline}
                        />
                      </SeatTarget>
                      {/* The hidden hand dips over the rail, below the plate. */}
                      {handSize > 0 && !eliminated && (
                        // biome-ignore lint/a11y/useSemanticElements: a fieldset would add form chrome
                        <div
                          className={styles.oppHand}
                          role='group'
                          aria-label={t('rootaccess.opponentHand', { name: getUsername(id) })}
                        >
                          <OpponentHand
                            count={handSize}
                            anchorName={handAnchor(id)}
                            enterFrom={DECK_ANCHOR}
                          />
                        </div>
                      )}
                    </div>
                  )
                })}
              </div>
            }
            board={
              <BoardStage
                label={t('rootaccess.centralDiscard')}
                maxFitScale={1.6}
                maxZoom={2.5}
                tid='ra-stage'
              >
                <div className={styles.discardSlot}>
                  <CentralDiscard
                    entries={shownDiscard}
                    discardPiles={discardPilesTyped}
                    getUsername={getUsername}
                    anchorName={DISCARD_ANCHOR}
                    acceptDrop={isMyTurn}
                  />
                  <span className={styles.slotLabel}>{t('rootaccess.discards')}</span>
                </div>
              </BoardStage>
            }
            objects={objects}
            bottom={
              <div className={styles.seat}>
                <div className={styles.seatInfo}>
                  <div className={styles.plate}>
                    {isSpectator ? (
                      localPlate
                    ) : (
                      <SeatTarget playerId={localPlayerId}>{localPlate}</SeatTarget>
                    )}
                  </div>
                </div>
                <div className={styles.handArea}>
                  {localHand.length > 0 && (
                    <HandDisplay
                      cards={shownHand.map(e => e.data)}
                      ids={shownHand.map(e => e.id)}
                      selectedCard={selectedCard}
                      selectedId={selectedId}
                      disabled={!isMyTurn || pending !== null}
                      onSelect={handleSelect}
                      onPlay={handleQuickPlay}
                      onDeselect={clearSelection}
                      blockedCards={blockedCards}
                      dropTarget={DISCARD_ANCHOR}
                    />
                  )}

                  {/* Floating action overlay: picker + play button, anchored above
                  the hand so it never pushes the layout. */}
                  {isMyTurn && selectedCard && !pending && (
                    <div
                      className={styles.actionOverlay}
                      role='dialog'
                      aria-label={t('rootaccess.play', { card: selectedCard })}
                    >
                      {needsTarget && !selectedTarget && (
                        <p className={styles.pickHint}>{t('rootaccess.pickSeat')}</p>
                      )}
                      <div className={styles.actions}>
                        <button type='button' className='btn btn-ghost' onClick={clearSelection}>
                          {t('common.cancel')}
                        </button>
                        <button
                          type='button'
                          className='btn btn-primary'
                          onClick={handleSubmit}
                          disabled={!isReadyToSubmit()}
                        >
                          {playLabel}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              </div>
            }
          />

          {/* Debugger modal */}
          {state.phase === 'debugger_pending' &&
            currentPlayerId === localPlayerId &&
            state.debugger_choices && (
              <DebuggerModal
                choices={state.debugger_choices as CardName[]}
                onConfirm={handleDebuggerConfirm}
              />
            )}

          {shownReveal && (
            <RevealDialog
              title={
                shownReveal.targetId
                  ? t('rootaccess.sniffedTitle', { name: getUsername(shownReveal.targetId) })
                  : t('rootaccess.youSniffed')
              }
              art={<Card size='md' front={<CardFace card={shownReveal.card} />} />}
              caption={CARD_META[shownReveal.card]?.label ?? shownReveal.card}
              waiting={reveals.waiting}
              onClose={reveals.dismiss}
            />
          )}

          {/* The last round of a match shows in the platform's match summary instead. */}
          {showRoundSummary && !isOver && state.phase !== 'game_over' && (
            <RoundSummary
              round={state.round - 1}
              winnerId={state.round_winner_id}
              players={roundSummaryPlayers}
              localPlayerId={localPlayerId}
              onDismiss={() => setShowRoundSummary(false)}
            />
          )}

          {/* Set-aside reveal modal — matches the discard history modal style. */}
          {showSetAside && state.set_aside_visible.length > 0 && (
            <ModalOverlay onClose={() => setShowSetAside(false)}>
              <div
                className={styles.setAsideModal}
                role='dialog'
                aria-modal='true'
                aria-labelledby='set-aside-title'
              >
                <header className={styles.setAsideHeader}>
                  <h2 id='set-aside-title' className={styles.setAsideTitle}>
                    {t('rootaccess.setAsideLabel')}
                  </h2>
                  <button
                    type='button'
                    className='btn btn-ghost btn-sm'
                    onClick={() => setShowSetAside(false)}
                    aria-label={t('common.closeDialog')}
                  >
                    <Icon name='close' />
                  </button>
                </header>
                <div className={styles.setAsideBody}>
                  {state.set_aside_visible.map((card, i) => (
                    <div
                      // biome-ignore lint/suspicious/noArrayIndexKey: set-aside cards are fixed for the round
                      key={`${card}-${i}`}
                      className={styles.setAsideRevealCard}
                    >
                      <CardFace card={card as CardName} />
                    </div>
                  ))}
                </div>
              </div>
            </ModalOverlay>
          )}
        </SeatAnnouncements>
      </SeatTargetingProvider>
    </CardTable>
  )
}
