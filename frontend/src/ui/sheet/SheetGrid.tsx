import { type KeyboardEvent, useMemo, useRef, useState } from 'react'
import { testId } from '@/utils/testId'
import { Mark, type MarkShape } from './Mark'
import styles from './Sheet.module.css'
import type { CellState, SheetCell, SheetGridProps, SheetRegion } from './types'

/** Words for each state, so nothing is conveyed by colour alone. */
export const STATE_TEXT: Record<CellState, string> = {
  empty: 'empty',
  available: 'available',
  pending: 'marked this round',
  marked: 'marked',
  crossed: 'crossed out',
  bonus: 'bonus',
  locked: 'locked',
}

export function markShapeFor(cell: Pick<SheetCell, 'state' | 'kind'>): MarkShape | null {
  switch (cell.state) {
    case 'crossed':
      return 'cross'
    case 'bonus':
      return 'star'
    case 'pending':
    case 'marked':
      switch (cell.kind) {
        case 'circle':
          return 'circle'
        case 'number':
          return 'digit'
        case 'tally':
          return 'tally'
        default:
          return 'check'
      }
    default:
      return null
  }
}

export function cellLabel(cell: SheetCell, region?: SheetRegion): string {
  const parts = [`Row ${cell.row + 1}, column ${cell.col + 1}`]
  if (region) parts.push(region.name)
  if (cell.printLabel) parts.push(cell.printLabel)
  parts.push(STATE_TEXT[cell.state])
  if ((cell.state === 'pending' || cell.state === 'marked') && cell.value !== undefined) {
    parts.push(String(cell.value))
  }
  return parts.join(', ')
}

const actionable = (c: SheetCell) => c.state === 'available' || c.state === 'pending'

/**
 * A sheet grid, rectangular or split into named regions. Fully controlled:
 * the game says which cells are available; the grid renders and reports.
 * Keyboard: arrows move, Home/End jump within a row, Enter or Space marks,
 * Backspace or Delete erases a mark made this round.
 */
export function SheetGrid({
  label,
  rows,
  cols,
  cells,
  regions = [],
  readOnly = false,
  onActivate,
  onErase,
  size = 'md',
}: SheetGridProps) {
  const byPos = useMemo(() => {
    const m = new Map<string, SheetCell>()
    for (const c of cells) m.set(`${c.row}:${c.col}`, c)
    return m
  }, [cells])
  const regionById = useMemo(() => new Map(regions.map(r => [r.id, r])), [regions])
  const [focusId, setFocusId] = useState<string | null>(null)
  const buttons = useRef(new Map<string, HTMLButtonElement>())

  const firstFocusable = cells.find(actionable) ?? cells[0]
  const rovingId = focusId && cells.some(c => c.id === focusId) ? focusId : firstFocusable?.id

  function moveFocus(from: SheetCell, dr: number, dc: number) {
    let r = from.row + dr
    let c = from.col + dc
    while (r >= 0 && r < rows && c >= 0 && c < cols) {
      const next = byPos.get(`${r}:${c}`)
      if (next) {
        setFocusId(next.id)
        buttons.current.get(next.id)?.focus()
        return
      }
      r += dr
      c += dc
    }
  }

  function edgeOf(cell: SheetCell, dr: number, dc: number): boolean {
    const n = byPos.get(`${cell.row + dr}:${cell.col + dc}`)
    return !n || n.region !== cell.region
  }

  function onKey(e: KeyboardEvent, cell: SheetCell) {
    const moves: Record<string, [number, number]> = {
      ArrowUp: [-1, 0],
      ArrowDown: [1, 0],
      ArrowLeft: [0, -1],
      ArrowRight: [0, 1],
    }
    if (moves[e.key]) {
      e.preventDefault()
      moveFocus(cell, ...moves[e.key])
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      const rowCells = cells.filter(c => c.row === cell.row).sort((a, b) => a.col - b.col)
      const target = e.key === 'Home' ? rowCells[0] : rowCells[rowCells.length - 1]
      if (target) {
        setFocusId(target.id)
        buttons.current.get(target.id)?.focus()
      }
    } else if ((e.key === 'Backspace' || e.key === 'Delete') && cell.state === 'pending') {
      e.preventDefault()
      onErase?.(cell)
    }
  }

  // ARIA grid pattern: CSS grid placement allows irregular sheets, which a
  // <table> cannot express; focus lives on the button inside each gridcell.
  return (
    // biome-ignore lint/a11y/useSemanticElements: irregular sheets need CSS grid placement
    <div
      className={styles.grid}
      data-size={size}
      data-readonly={readOnly || undefined}
      style={{ gridTemplateColumns: `repeat(${cols}, var(--sheet-cell))` }}
      role='grid'
      aria-label={label}
      aria-readonly={readOnly || undefined}
      {...testId('sheet-grid')}
    >
      {Array.from({ length: rows }, (_, r) => (
        // `display: contents` keeps the grid layout while exposing rows to assistive tech.
        // biome-ignore lint/suspicious/noArrayIndexKey: rows are positional
        // biome-ignore lint/a11y/useSemanticElements: rows of the ARIA grid above
        // biome-ignore lint/a11y/useFocusableInteractive: focus is on the cell buttons
        <div key={r} role='row' className={styles.gridRow}>
          {cells
            .filter(c => c.row === r)
            .sort((a, b) => a.col - b.col)
            .map(cell => {
              const region = cell.region ? regionById.get(cell.region) : undefined
              const canAct = !readOnly && actionable(cell)
              return (
                // biome-ignore lint/a11y/useSemanticElements: cells of the ARIA grid above
                // biome-ignore lint/a11y/useFocusableInteractive: the button inside takes focus
                <div
                  key={cell.id}
                  role='gridcell'
                  className={styles.cellWrap}
                  style={{ gridRow: cell.row + 1, gridColumn: cell.col + 1 }}
                  data-tone={region?.tone}
                  data-region-complete={region?.complete || undefined}
                  data-edge-top={edgeOf(cell, -1, 0) || undefined}
                  data-edge-right={edgeOf(cell, 0, 1) || undefined}
                  data-edge-bottom={edgeOf(cell, 1, 0) || undefined}
                  data-edge-left={edgeOf(cell, 0, -1) || undefined}
                >
                  <button
                    type='button'
                    ref={el => {
                      if (el) buttons.current.set(cell.id, el)
                      else buttons.current.delete(cell.id)
                    }}
                    className={styles.cell}
                    data-state={cell.state}
                    data-kind={cell.kind ?? 'check'}
                    aria-label={cellLabel(cell, region)}
                    aria-disabled={!canAct || undefined}
                    tabIndex={readOnly ? -1 : cell.id === rovingId ? 0 : -1}
                    onFocus={() => setFocusId(cell.id)}
                    onClick={() => canAct && onActivate?.(cell)}
                    onKeyDown={e => !readOnly && onKey(e, cell)}
                    {...testId(`sheet-cell-${cell.id}`)}
                  >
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
                    {cell.state === 'locked' && (
                      <span className={styles.lockGlyph} aria-hidden='true'>
                        <svg viewBox='0 0 20 20' aria-hidden='true'>
                          <rect x='5' y='9' width='10' height='8' rx='1.5' />
                          <path d='M7 9V7a3 3 0 0 1 6 0v2' />
                        </svg>
                      </span>
                    )}
                  </button>
                </div>
              )
            })}
        </div>
      ))}
    </div>
  )
}
