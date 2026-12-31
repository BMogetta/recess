import type { ReactNode } from 'react'
import { testId } from '@/utils/testId'
import styles from './GameTable.module.css'

export interface GameTableProps {
  /** The play area on the felt, usually a BoardStage. Gets every pixel left. */
  board: ReactNode
  /**
   * The seat across the table: the opponent's hidden hand and counters. It
   * straddles the top edge of the felt, half over it.
   */
  top?: ReactNode
  /**
   * The local player's seat: their hand, straddling the bottom edge of the
   * felt so cards rise from below the table.
   */
  bottom?: ReactNode
  /** Objects lying on the felt beside the board: decks, discard pile. */
  objects?: ReactNode
  /**
   * Floating layer over the board cell (status bar, help popover). It takes
   * no layout space; position children absolutely and give the BoardStage
   * matching `insets` so the fit view keeps them clear.
   */
  overlay?: ReactNode
  /** Extra class on the root, for game-specific size variables. */
  className?: string
  /** Test id of the root element. */
  tid?: string
}

/**
 * Game-agnostic table layout: a felt that dominates the screen, a seat across
 * it and the player's own seat, both overlapping the felt edges, with table
 * objects beside the board and a floating overlay. Like GameViewport it fits
 * its parent exactly, so the page never scrolls. The felt sits in a rail
 * (its border) that drops a shadow onto the room around the table, under a
 * pool of light; the game page paints the room.
 *
 * The root is a size container (`game-table`). Sizes it exposes:
 * - `--gt-card-w`: base card width for the current height.
 * - `--gt-hand-card-w`: own hand card width, the base times the player's
 *   hand card size preference (fed to the card kit as `--card-w-md` in the
 *   bottom seat).
 * - `--gt-top-in` / `--gt-bottom-in`: how far each seat reaches over the
 *   felt; the felt pads by the same amounts so the board is never covered.
 */
export function GameTable({
  board,
  top,
  bottom,
  objects,
  overlay,
  className,
  tid = 'game-table',
}: GameTableProps) {
  return (
    <div
      className={className ? `${styles.root} ${className}` : styles.root}
      data-game-viewport=''
      data-game-table=''
      {...testId(tid)}
    >
      <div
        className={styles.grid}
        data-top={top !== undefined || undefined}
        data-bottom={bottom !== undefined || undefined}
      >
        {top !== undefined && (
          <div className={styles.top} {...testId('gv-opponents')}>
            {top}
          </div>
        )}
        <div className={styles.felt} data-objects={objects !== undefined || undefined}>
          <div className={styles.board} {...testId('gv-board')}>
            {board}
            {overlay !== undefined && <div className={styles.overlay}>{overlay}</div>}
          </div>
          {objects !== undefined && (
            <div className={styles.objects} {...testId('gt-objects')}>
              {objects}
            </div>
          )}
        </div>
        {bottom !== undefined && (
          <div className={styles.bottom} {...testId('gv-hand')}>
            {bottom}
          </div>
        )}
      </div>
    </div>
  )
}
