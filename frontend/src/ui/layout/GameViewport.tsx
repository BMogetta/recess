import { type ReactNode, useId, useState } from 'react'
import { testId } from '@/utils/testId'
import styles from './GameViewport.module.css'

/** Where the opponents region sits on wide screens. */
export type OpponentsPlacement = 'top' | 'side'

export interface GameViewportProps {
  /** The shared play area. It gets every pixel the other regions leave. */
  board: ReactNode
  /** Other players: names, scores, hidden hands. */
  opponents?: ReactNode
  /** The local player's hand and personal info, docked at the bottom. */
  hand?: ReactNode
  /** Turn hint and move buttons, between the board and the hand. */
  actions?: ReactNode
  /** Secondary info (log, supply, legend). A side column on wide screens,
   *  a toggleable panel over the board on narrow ones. */
  side?: ReactNode
  /** Accessible name of the side panel, also the text of its toggle. */
  sideLabel?: string
  /**
   * 'top' (default) puts the opponents above the board. 'side' moves them to
   * the top of the side column on wide screens, which leaves the board more
   * height; narrow screens always stack them on top.
   */
  opponentsPlacement?: OpponentsPlacement
  /** Extra class on the root, for game-specific size variables. */
  className?: string
  /** Test id of the root element. */
  tid?: string
}

/**
 * Game-agnostic in-game layout that always fits the space its parent gives
 * it, so the page never scrolls during a game. It is a size container
 * (`game-viewport`) and its board region is another (`gv-board`), so game
 * styles can size cards and boards with container query units:
 *
 * - `--gv-card-w` is the base hand card width that fits the current height;
 *   the hand region feeds it, times the player's `--hand-card-scale`, to
 *   the card kit as `--card-w-md`.
 * - Board content can use `cqw` / `cqh` of the board region directly.
 *
 * Wide screens: opponents, board, actions and hand stack in the main column,
 * with an optional side column. At 768px of container width and below the
 * side column folds into a panel the player opens over the board, so the
 * board and the own hand both stay on screen.
 */
export function GameViewport({
  board,
  opponents,
  hand,
  actions,
  side,
  sideLabel,
  opponentsPlacement = 'top',
  className,
  tid = 'game-viewport',
}: GameViewportProps) {
  const [sideOpen, setSideOpen] = useState(false)
  const sideId = useId()
  const hasSide = side !== undefined && side !== null && side !== false
  const railOpponents = opponentsPlacement === 'side' && opponents !== undefined

  return (
    <div
      className={className ? `${styles.root} ${className}` : styles.root}
      data-game-viewport=''
      {...testId(tid)}
    >
      <div
        className={styles.grid}
        data-side={hasSide || railOpponents || undefined}
        data-opponents={opponentsPlacement}
        data-side-open={sideOpen || undefined}
      >
        {opponents !== undefined && (
          <div className={styles.opponents} {...testId('gv-opponents')}>
            {opponents}
          </div>
        )}
        <div className={styles.board} {...testId('gv-board')}>
          {board}
        </div>
        {hasSide && (
          <>
            <button
              type='button'
              className={`btn btn-ghost btn-sm ${styles.sideToggle}`}
              aria-expanded={sideOpen}
              aria-controls={sideId}
              onClick={() => setSideOpen(o => !o)}
              {...testId('gv-side-toggle')}
            >
              {sideLabel}
            </button>
            <section
              id={sideId}
              className={styles.side}
              aria-label={sideLabel}
              {...testId('gv-side')}
            >
              {side}
            </section>
          </>
        )}
        {actions !== undefined && (
          <div className={styles.actions} {...testId('gv-actions')}>
            {actions}
          </div>
        )}
        {hand !== undefined && (
          <div className={styles.hand} {...testId('gv-hand')}>
            {hand}
          </div>
        )}
      </div>
    </div>
  )
}
