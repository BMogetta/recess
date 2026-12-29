import { type CSSProperties, type KeyboardEvent, useId, useMemo, useRef, useState } from 'react'
import { testId } from '@/utils/testId'
import styles from './Freeform.module.css'
import { enclosingCircle, HEX_DIRECTIONS, type HexDirection, hullPath } from './layout'
import { Mark } from './Mark'
import { markShapeFor, STATE_TEXT } from './SheetGrid'
import type { CellTint, FreeformCell, FreeformGroup, FreeformSheetProps } from './types'

/** Every tint pairs its colour with a ring style and a glyph. */
export const TINTS: Record<CellTint, { glyph: string; ring: 'double' | 'dashed'; name: string }> = {
  blue: { glyph: '◆', ring: 'double', name: 'blue' },
  green: { glyph: '✦', ring: 'dashed', name: 'green' },
}

function listNames(names: string[]): string {
  if (names.length <= 1) return names.join('')
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
}

export function freeformLabel(
  cell: FreeformCell,
  groupsById: Map<string, FreeformGroup>,
  [one, many]: [string, string] = ['group', 'groups'],
): string {
  const parts = [cell.position]
  const names = (cell.groups ?? []).map(g => groupsById.get(g)?.name ?? g).sort()
  if (names.length > 0) parts.push(`${names.length === 1 ? one : many} ${listNames(names)}`)
  if (cell.printLabel) parts.push(cell.printLabel)
  if (cell.tint) parts.push(TINTS[cell.tint].name)
  parts.push(STATE_TEXT[cell.state])
  if ((cell.state === 'pending' || cell.state === 'marked') && cell.value !== undefined) {
    parts.push(String(cell.value))
  }
  return parts.join(', ')
}

const SPATIAL: Record<string, [number, number]> = {
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
}

/** Nearest cell roughly in a direction (within 60 degrees of it). */
function nearestInDirection(from: FreeformCell, cells: FreeformCell[], [dx, dy]: [number, number]) {
  let best: FreeformCell | null = null
  let bestScore = Number.POSITIVE_INFINITY
  for (const c of cells) {
    if (c.id === from.id) continue
    const vx = c.x - from.x
    const vy = c.y - from.y
    const dist = Math.hypot(vx, vy)
    const cos = (vx * dx + vy * dy) / (dist || 1)
    if (cos < 0.5) continue
    // Ties (two cells equally up, say) go to the one further right.
    const score = dist * (2 - cos) - vx * 1e-6
    if (score < bestScore) {
      bestScore = score
      best = c
    }
  }
  return best
}

/** Hex boards: Up and Down go up-right and down-right; with Shift, up-left and down-left. */
function hexStep(e: KeyboardEvent): HexDirection | null {
  switch (e.key) {
    case 'ArrowLeft':
      return 'west'
    case 'ArrowRight':
      return 'east'
    case 'ArrowUp':
      return e.shiftKey ? 'northWest' : 'northEast'
    case 'ArrowDown':
      return e.shiftKey ? 'southWest' : 'southEast'
    default:
      return null
  }
}

const actionable = (c: FreeformCell) => c.state === 'available' || c.state === 'pending'

/**
 * A sheet whose cells sit anywhere and may belong to several groups at
 * once (overlapping flowers, rings). Controlled like SheetGrid: the game says
 * which cells are available, the sheet renders and reports intents.
 */
export function FreeformSheet({
  label,
  cells,
  groups = [],
  width,
  height,
  cellSize,
  groupNoun = ['group', 'groups'],
  background,
  readOnly = false,
  onActivate,
  onErase,
}: FreeformSheetProps) {
  const helpId = useId()
  const groupsById = useMemo(() => new Map(groups.map(g => [g.id, g])), [groups])
  const [focusId, setFocusId] = useState<string | null>(null)
  const refs = useRef(new Map<string, HTMLButtonElement>())
  const isHex = cells.length > 0 && cells.every(c => c.hex)

  const roving =
    focusId && cells.some(c => c.id === focusId)
      ? focusId
      : (cells.find(actionable) ?? cells[0])?.id

  function focus(cell: FreeformCell | null | undefined) {
    if (!cell) return
    setFocusId(cell.id)
    refs.current.get(cell.id)?.focus()
  }

  function onKey(e: KeyboardEvent, cell: FreeformCell) {
    if (e.key in SPATIAL) {
      e.preventDefault()
      const dir = isHex ? hexStep(e) : null
      if (dir && cell.hex) {
        const [dq, dr] = HEX_DIRECTIONS[dir]
        const target = cells.find(
          c => c.hex?.q === cell.hex!.q + dq && c.hex?.r === cell.hex!.r + dr,
        )
        if (target) return focus(target)
        // Off the board that way: fall back to the nearest cell in the arrow's direction.
      }
      focus(nearestInDirection(cell, cells, SPATIAL[e.key]))
    } else if ((e.key === 'Backspace' || e.key === 'Delete') && cell.state === 'pending') {
      e.preventDefault()
      onErase?.(cell)
    }
  }

  const pad = cellSize * 0.62
  const outlines = groups.map(g => {
    const members = cells.filter(c => c.groups?.includes(g.id))
    const outline = g.outline ?? { type: 'circle' as const }
    if (outline.type === 'none' || members.length === 0) return null
    if (outline.type === 'hull') {
      return {
        group: g,
        kind: 'hull' as const,
        d: hullPath(members, pad),
        labelAt: enclosingCircle(members, pad),
      }
    }
    const auto = enclosingCircle(members, pad)
    const circle = { cx: outline.cx ?? auto.cx, cy: outline.cy ?? auto.cy, r: outline.r ?? auto.r }
    return { group: g, kind: 'circle' as const, circle, labelAt: circle }
  })

  // Keep every cell at least ~40px across: the board scrolls inside its area below that.
  const minWidth = `${Math.ceil((width / cellSize) * 40)}px`

  return (
    <div className={styles.scroller}>
      <p id={helpId} className={styles.srOnly}>
        Arrow keys move between cells
        {isHex
          ? '; Up and Down go up-right and down-right, add Shift for up-left and down-left'
          : ''}
        . Enter or Space marks, Backspace or Delete erases this round&apos;s mark.
      </p>
      {/* biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a play area */}
      <div
        className={styles.board}
        style={{ aspectRatio: `${width} / ${height}`, minWidth } as CSSProperties}
        role='group'
        aria-label={label}
        aria-describedby={helpId}
        data-readonly={readOnly || undefined}
        {...testId('freeform-sheet')}
      >
        <svg className={styles.layer} viewBox={`0 0 ${width} ${height}`} aria-hidden='true'>
          {background}
          {outlines.map(o =>
            o === null ? null : (
              <g
                key={o.group.id}
                className={styles.outline}
                data-complete={o.group.complete || undefined}
              >
                {o.kind === 'circle' ? (
                  <circle cx={o.circle.cx} cy={o.circle.cy} r={o.circle.r} />
                ) : (
                  <path d={o.d} />
                )}
              </g>
            ),
          )}
        </svg>
        {cells.map(cell => {
          const canAct = !readOnly && actionable(cell)
          const complete = cell.groups?.some(g => groupsById.get(g)?.complete)
          const tint = cell.tint ? TINTS[cell.tint] : undefined
          return (
            <button
              key={cell.id}
              type='button'
              ref={el => {
                if (el) refs.current.set(cell.id, el)
                else refs.current.delete(cell.id)
              }}
              className={styles.cell}
              style={{
                left: `${(cell.x / width) * 100}%`,
                top: `${(cell.y / height) * 100}%`,
                width: `${(cellSize / width) * 100}%`,
              }}
              data-state={cell.state}
              data-tint={cell.tint}
              data-ring={tint?.ring}
              data-shared={(cell.groups?.length ?? 0) > 1 || undefined}
              data-complete={complete || undefined}
              aria-label={freeformLabel(cell, groupsById, groupNoun)}
              aria-disabled={!canAct || undefined}
              tabIndex={readOnly ? -1 : cell.id === roving ? 0 : -1}
              onFocus={() => setFocusId(cell.id)}
              onClick={() => canAct && onActivate?.(cell)}
              onKeyDown={e => !readOnly && onKey(e, cell)}
              {...testId(`freeform-cell-${cell.id}`)}
            >
              {tint && (
                <span className={styles.tintGlyph} aria-hidden='true' data-tint-glyph={cell.tint}>
                  {tint.glyph}
                </span>
              )}
              {cell.print && (
                <span className={styles.print} aria-hidden='true'>
                  {cell.print}
                </span>
              )}
              <Mark
                shape={markShapeFor(cell)}
                value={cell.value}
                pending={cell.state === 'pending'}
                seed={cell.id}
              />
            </button>
          )
        })}
        {/* Group names sit above the cells, with a paper halo, so cells never hide them. */}
        <svg className={styles.names} viewBox={`0 0 ${width} ${height}`} aria-hidden='true'>
          {outlines.map(o => {
            if (o === null || o.group.labelPosition === 'none') return null
            const { x, y } = namePoint(
              o.labelAt,
              o.group.labelPosition ?? 'outward',
              width,
              height,
              cellSize,
            )
            return (
              <text
                key={o.group.id}
                className={styles.groupName}
                data-complete={o.group.complete || undefined}
                x={x}
                y={y}
                fontSize={cellSize * 0.36}
                strokeWidth={cellSize * 0.12}
                textAnchor='middle'
                dominantBaseline='middle'
              >
                {o.group.name}
              </text>
            )
          })}
        </svg>
      </div>
    </div>
  )
}

/** Point on the outline where a group's name goes. */
function namePoint(
  at: { cx: number; cy: number; r: number },
  position: 'outward' | 'above' | 'below' | 'none',
  width: number,
  height: number,
  cellSize: number,
): { x: number; y: number } {
  const gap = cellSize * 0.28
  if (position === 'above') return { x: at.cx, y: at.cy - at.r - gap }
  if (position === 'below') return { x: at.cx, y: at.cy + at.r + gap }
  const dx = at.cx - width / 2
  const dy = at.cy - height / 2
  const len = Math.hypot(dx, dy)
  // A group in the middle has no outward side: put its name on top.
  if (len < cellSize * 0.5) return { x: at.cx, y: at.cy - at.r - gap }
  return { x: at.cx + (dx / len) * (at.r + gap), y: at.cy + (dy / len) * (at.r + gap) }
}
