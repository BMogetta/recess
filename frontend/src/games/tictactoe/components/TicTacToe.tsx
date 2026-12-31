import { MotionConfig, motion } from 'motion/react'
import { useTranslation } from 'react-i18next'
import { scaleTransition, useMotionScale } from '@/hooks/useMotionPreference'
import { useGameSounds } from '@/lib/sfx'
import { useRoomStore } from '@/stores/roomStore'
import { Avatar, type AvatarSpec, avatarFromList } from '@/ui/avatar'
import { HintMarker, hintTargetClass, useHintsEnabled } from '@/ui/hints'
import { GameTable } from '@/ui/layout'
import { SeatReaction } from '@/ui/reactions'
import { useGameHotkeys } from '@/ui/shortcuts'
import { BoardStage } from '@/ui/stage'
import { testId } from '@/utils/testId'
import { TIC_TAC_TOE_HOTKEYS } from '../shortcuts'
import { ticTacToeSoundEvents, ticTacToeSounds } from './sounds'
import styles from './TicTacToe.module.css'
import { SQUARED_PAPER } from './tableMaterial'

const SQUARE_KEYS = Object.values(TIC_TAC_TOE_HOTKEYS)

/** @package */
export interface TicTacToeState {
  board: string[] // 9 cells, "" = empty, "X" or "O"
  marks: Record<string, string> // playerID → "X" | "O"
  players: string[] // [player0ID, player1ID]
}

/** @package */
export const LINES = [
  [0, 1, 2],
  [3, 4, 5],
  [6, 7, 8],
  [0, 3, 6],
  [1, 4, 7],
  [2, 5, 8],
  [0, 4, 8],
  [2, 4, 6],
] as const

/** Display-only: the completed line, if any, to draw a strike through it. @package */
export function winningLine(board: string[]): readonly [number, number, number] | null {
  for (const line of LINES) {
    const [a, b, c] = line
    if (board[a] && board[a] === board[b] && board[a] === board[c]) return line
  }
  return null
}

/**
 * Move hints: empty cells that win right away for `mine`, or that stop
 * `theirs` from winning on their next move. A win outranks a block.
 *
 * @package
 */
export function hintCells(
  board: readonly string[],
  mine: string,
  theirs: string,
): Map<number, 'win' | 'block'> {
  const hints = new Map<number, 'win' | 'block'>()
  if (winningLine([...board])) return hints
  for (const mark of [mine, theirs]) {
    if (!mark) continue
    for (const line of LINES) {
      const cells = line.map(i => board[i])
      const empty = line.filter(i => board[i] === '')
      if (
        empty.length === 1 &&
        cells.filter(c => c === mark).length === 2 &&
        !hints.has(empty[0])
      ) {
        hints.set(empty[0], mark === mine ? 'win' : 'block')
      }
    }
  }
  return hints
}

const HINT_KEYS = { win: 'game.hints.winningMove', block: 'game.hints.blockingMove' } as const

/** Center of a cell in the board's 0..300 SVG space. */
function cellCenter(i: number): { x: number; y: number } {
  return { x: (i % 3) * 100 + 50, y: Math.floor(i / 3) * 100 + 50 }
}

const DRAW = { type: 'spring', stiffness: 160, damping: 22 } as const

function Mark({ mark, ghost = false }: { mark: string; ghost?: boolean }) {
  const initial = ghost ? false : { pathLength: 0, opacity: 0 }
  const animate = { pathLength: 1, opacity: 1 }
  return (
    <svg
      className={`${styles.mark} ${mark === 'X' ? styles.markX : styles.markO} ${ghost ? styles.markGhost : ''}`}
      viewBox='0 0 100 100'
      aria-hidden='true'
    >
      {mark === 'X' ? (
        <>
          <motion.path d='M28 28 L72 72' initial={initial} animate={animate} transition={DRAW} />
          <motion.path
            d='M72 28 L28 72'
            initial={initial}
            animate={animate}
            transition={{ ...DRAW, delay: ghost ? 0 : 0.12 }}
          />
        </>
      ) : (
        <motion.circle
          cx='50'
          cy='50'
          r='23'
          initial={initial}
          animate={animate}
          transition={DRAW}
          style={{ rotate: -90 }}
        />
      )}
    </svg>
  )
}

interface Props {
  state: TicTacToeState
  currentPlayerId: string
  localPlayerId: string
  onMove: (cell: number) => void
  disabled: boolean
  /** Roster, used to render the opponent label + presence dot. */
  players?: {
    id: string
    username: string
    is_bot?: boolean
    bot_profile?: 'easy' | 'medium' | 'hard' | 'aggressive'
    /** From the room's player list; null when it carried none. */
    avatar?: AvatarSpec | null
  }[]
}

/** @package */
export function TicTacToeBoard({
  state,
  currentPlayerId,
  localPlayerId,
  onMove,
  disabled,
  players = [],
}: Props) {
  const { board, marks } = state
  const win = winningLine(board)
  const localMark = marks[localPlayerId]
  const isMyTurn = currentPlayerId === localPlayerId && !disabled
  const presenceMap = useRoomStore(s => s.presenceMap)
  const { t } = useTranslation()
  const motionScale = useMotionScale()
  const hintsOn = useHintsEnabled()
  const opponentMark = Object.entries(marks).find(([id]) => id !== localPlayerId)?.[1] ?? ''
  const hints =
    hintsOn && isMyTurn && localMark
      ? hintCells(board, localMark, opponentMark)
      : new Map<number, 'win' | 'block'>()
  useGameSounds(ticTacToeSounds, state, ticTacToeSoundEvents)

  const opponentId = state.players.includes(localPlayerId)
    ? state.players.find(id => id !== localPlayerId)
    : state.players[0]
  const opponent = players.find(p => p.id === opponentId) ?? null
  const opponentIsBot = opponent?.is_bot ?? false
  const opponentBotProfile = opponent?.bot_profile
  // Bots are always "there" — presence is only meaningful for humans.
  const opponentOnline = opponent && !opponentIsBot ? (presenceMap[opponent.id] ?? false) : true

  // Number keys mark a square, as a click on it would.
  useGameHotkeys(
    'tictactoe',
    SQUARE_KEYS.map((hotkey, i) => ({
      hotkey,
      run: () => onMove(i),
      enabled: isMyTurn && board[i] === '',
    })),
  )

  const isSpectator = !state.players.includes(localPlayerId)
  const selfId = isSpectator ? (state.players[1] ?? '') : localPlayerId
  const selfInfo = players.find(p => p.id === selfId)
  const gameOver = win !== null || board.every(c => c !== '')

  return (
    <GameTable
      tid='ttt-viewport'
      material={SQUARED_PAPER}
      className={styles.table}
      top={
        opponent ? (
          <section
            className={styles.seat}
            data-turn={(currentPlayerId === opponent.id && !gameOver) || undefined}
            aria-label={opponent.username}
          >
            {!opponentIsBot && (
              <span
                className={styles.presenceDot}
                data-online={String(opponentOnline)}
                {...testId('opponent-presence-dot')}
              />
            )}
            <SeatReaction playerId={opponent.id}>
              <Avatar playerId={opponent.id} spec={avatarFromList(opponent)} size='sm' />
            </SeatReaction>
            <span className={styles.opponentName}>{opponent.username}</span>
            {opponentIsBot && (
              <span className={styles.botBadge}>
                {t('room.bot')}
                {opponentBotProfile && (
                  <>
                    <span className={styles.botBadgeSep} aria-hidden='true'>
                      ·
                    </span>
                    <span className={styles.botBadgeProfile}>{opponentBotProfile}</span>
                  </>
                )}
              </span>
            )}
            <MarkChip mark={marks[opponent.id] ?? ''} />
          </section>
        ) : undefined
      }
      bottom={
        selfId ? (
          <section
            className={styles.seat}
            data-turn={(currentPlayerId === selfId && !gameOver) || undefined}
            aria-label={isSpectator ? (selfInfo?.username ?? '') : t('common.you')}
          >
            <SeatReaction playerId={selfId}>
              <Avatar playerId={selfId} spec={avatarFromList(selfInfo)} size='sm' />
            </SeatReaction>
            <span className={styles.opponentName}>
              {isSpectator ? (selfInfo?.username ?? '') : t('common.you')}
            </span>
            <MarkChip mark={marks[selfId] ?? ''} />
            {isMyTurn && <span className={styles.turnChip}>{t('game.yourTurn')}</span>}
          </section>
        ) : undefined
      }
      board={
        <BoardStage label={t('ttt.board')} maxFitScale={1.8} maxZoom={2} tid='ttt-stage'>
          <MotionConfig reducedMotion='user'>
            <div className={styles.board} data-my-turn={isMyTurn || undefined}>
              {/* Grid lines drawn in as the board appears */}
              <svg className={styles.grid} viewBox='0 0 300 300' aria-hidden='true'>
                {[100, 200].map((p, k) => (
                  <g key={p}>
                    <motion.line
                      x1={p}
                      y1='14'
                      x2={p}
                      y2='286'
                      initial={{ pathLength: 0 }}
                      animate={{ pathLength: 1 }}
                      transition={scaleTransition(
                        { duration: 0.5, delay: k * 0.08, ease: [0.3, 0.7, 0.2, 1] },
                        motionScale,
                      )}
                    />
                    <motion.line
                      x1='14'
                      y1={p}
                      x2='286'
                      y2={p}
                      initial={{ pathLength: 0 }}
                      animate={{ pathLength: 1 }}
                      transition={scaleTransition(
                        { duration: 0.5, delay: 0.16 + k * 0.08, ease: [0.3, 0.7, 0.2, 1] },
                        motionScale,
                      )}
                    />
                  </g>
                ))}
              </svg>

              {board.map((cell, i) => {
                const isEmpty = cell === ''
                const isClickable = isEmpty && isMyTurn
                const inWin = win?.includes(i) ?? false
                const hint = isClickable ? hints.get(i) : undefined
                const cellLabel = isEmpty
                  ? t('ttt.cell', { n: i })
                  : t('ttt.cellMark', { n: i, mark: cell })

                return (
                  <button
                    type='button'
                    // biome-ignore lint/suspicious/noArrayIndexKey: cells are positional
                    key={i}
                    data-cell={i}
                    data-win={inWin || undefined}
                    data-hint={hint}
                    className={`${styles.cell} ${!isEmpty ? styles.cellFilled : ''} ${isClickable ? styles.cellHoverable : ''} ${hint ? hintTargetClass : ''}`}
                    onClick={() => isClickable && onMove(i)}
                    disabled={!isClickable}
                    aria-label={hint ? `${cellLabel}. ${t(HINT_KEYS[hint])}` : cellLabel}
                  >
                    {hint && <HintMarker kind={hint} />}
                    {cell !== '' && (
                      <>
                        <Mark mark={cell} />
                        {/* Text copy of the mark for text-based queries (replay e2e). */}
                        <span className={styles.srOnly}>{cell}</span>
                      </>
                    )}
                    {isEmpty && isMyTurn && localMark && (
                      <span className={styles.hoverSymbol}>
                        <Mark mark={localMark} ghost={true} />
                      </span>
                    )}
                  </button>
                )
              })}

              {win && (
                <svg className={styles.strike} viewBox='0 0 300 300' aria-hidden='true'>
                  <motion.line
                    x1={cellCenter(win[0]).x}
                    y1={cellCenter(win[0]).y}
                    x2={cellCenter(win[2]).x}
                    y2={cellCenter(win[2]).y}
                    initial={{ pathLength: 0, opacity: 0 }}
                    animate={{ pathLength: 1, opacity: 1 }}
                    transition={scaleTransition(
                      { duration: 0.45, delay: 0.25, ease: [0.3, 0.7, 0.2, 1] },
                      motionScale,
                    )}
                  />
                </svg>
              )}
            </div>
          </MotionConfig>
        </BoardStage>
      }
    />
  )
}

/** The seat's mark, drawn as on the board, with its letter for text queries. */
function MarkChip({ mark }: { mark: string }) {
  if (!mark) return null
  return (
    <span className={styles.markChip}>
      <Mark mark={mark} ghost={true} />
      <span className={styles.srOnly}>{mark}</span>
    </span>
  )
}
