import type { ReactNode } from 'react'
import { PlaneProbes } from '@/ui/plane'
import { testId } from '@/utils/testId'
import styles from './GameTable.module.css'

/**
 * A game's own table surface, defined in the game's folder. The class sets
 * `--gt-material-base` (opaque paper or cloth colour), `--gt-material-layers`
 * (background layers drawn over it, each ending in `padding-box` so it stays
 * off the rail) and optionally `--gt-material-light` and `--gt-material-edge`
 * (the pool of light on it and its shaded edge). Keep it quieter than the cards: styles/__tests__/
 * preferences-contrast.test.ts caps its line contrast and checks the card
 * faces against it. The table style preference "felt" and high contrast
 * drop it for the theme's plain felt.
 */
export interface TableMaterial {
  /** Stable name, mirrored as `data-material` on the felt. */
  id: string
  /** Class from the game's CSS module that sets the material variables. */
  className: string
}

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
  /** The game's table surface; plain felt when absent. */
  material?: TableMaterial
  /** Extra class on the root, for game-specific size variables. */
  className?: string
  /** Test id of the root element. */
  tid?: string
}

/**
 * Game-agnostic table layout: a felt that dominates the screen, a seat across
 * it and the player's own seat, both overlapping the felt edges, with table
 * objects beside the board and a floating overlay. It fits its parent
 * exactly, so the page never scrolls. The felt sits in a rail
 * (its border) that drops a shadow onto the room around the table, under a
 * pool of light; the game page paints the room. A game can lay its own
 * `material` on the felt; every card on the table gets a rim (`--card-rim`)
 * so it separates from whatever surface is under it.
 *
 * The far seat and the felt share one plane, which the table perspective
 * preference (`--table-plane-transform`) can tilt away from the player
 * around its near edge; the own seat stays upright in front of it. Pointer
 * and card positions on the plane are mapped through its probes
 * (`ui/plane`).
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
  material,
  className,
  tid = 'game-table',
}: GameTableProps) {
  return (
    <div
      className={className ? `${styles.root} ${className}` : styles.root}
      data-game-table=''
      {...testId(tid)}
    >
      <div
        className={styles.grid}
        data-top={top !== undefined || undefined}
        data-bottom={bottom !== undefined || undefined}
      >
        <div className={styles.plane} data-table-plane=''>
          <PlaneProbes />
          {top !== undefined && (
            <div className={styles.top} data-gt-seat='top' {...testId('gv-opponents')}>
              {top}
            </div>
          )}
          <div
            className={material ? `${styles.felt} ${material.className}` : styles.felt}
            data-objects={objects !== undefined || undefined}
            data-material={material?.id}
            {...testId('gt-felt')}
          >
            <div className={styles.board} data-gt-board='' {...testId('gv-board')}>
              {board}
              {overlay !== undefined && <div className={styles.overlay}>{overlay}</div>}
            </div>
            {objects !== undefined && (
              <div className={styles.objects} {...testId('gt-objects')}>
                {objects}
              </div>
            )}
          </div>
        </div>
        {bottom !== undefined && (
          <div className={styles.bottom} data-gt-seat='bottom' {...testId('gv-hand')}>
            {bottom}
          </div>
        )}
      </div>
    </div>
  )
}
