import { type KeyboardEvent, useRef } from 'react'
import { testId } from '@/utils/testId'
import { Mark } from './Mark'
import styles from './Sheet.module.css'
import { STATE_TEXT } from './SheetGrid'
import type { CellState, TrackProps } from './types'

/**
 * A row of boxes filled in order (a resource or damage track), with
 * milestones that light up once reached. Controlled: `available` says the
 * next box may be marked; the track only reports intents.
 */
export function Track({
  label,
  length,
  filled,
  pending = 0,
  available = false,
  kind = 'check',
  milestones = [],
  readOnly = false,
  onActivate,
  onErase,
}: TrackProps) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const reached = filled + pending
  const nextIndex = reached < length ? reached : -1

  function stateOf(i: number): CellState {
    if (i < filled) return kind === 'cross' ? 'crossed' : 'marked'
    if (i < reached) return 'pending'
    if (i === nextIndex && available && !readOnly) return 'available'
    return 'empty'
  }

  function onKey(e: KeyboardEvent, i: number) {
    if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
      e.preventDefault()
      const j = Math.max(0, Math.min(length - 1, i + (e.key === 'ArrowRight' ? 1 : -1)))
      refs.current[j]?.focus()
    } else if ((e.key === 'Backspace' || e.key === 'Delete') && stateOf(i) === 'pending') {
      e.preventDefault()
      onErase?.()
    }
  }

  const focusIndex = nextIndex >= 0 ? nextIndex : length - 1

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a sheet track
    <div
      className={styles.track}
      role='group'
      aria-label={`${label}, ${reached} of ${length}`}
      {...testId('sheet-track')}
    >
      <span className={styles.trackLabel} aria-hidden='true'>
        {label}
      </span>
      <div className={styles.trackBoxes}>
        {Array.from({ length }, (_, i) => {
          const state = stateOf(i)
          const milestone = milestones.find(m => m.at === i + 1)
          const lit = milestone ? reached >= milestone.at : false
          const canAct = !readOnly && (state === 'available' || state === 'pending')
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: track boxes are positional
            <span key={i} className={styles.trackSlot}>
              {milestone && (
                <span className={styles.milestone} data-lit={lit || undefined}>
                  <span aria-hidden='true'>{lit ? '★' : '☆'}</span>
                  <span className={styles.milestoneText}>{milestone.label}</span>
                </span>
              )}
              <button
                type='button'
                ref={el => {
                  refs.current[i] = el
                }}
                className={styles.trackBox}
                data-state={state}
                data-milestone={milestone ? 'true' : undefined}
                aria-label={`${label} ${i + 1} of ${length}, ${STATE_TEXT[state]}${
                  milestone ? `, milestone ${milestone.label}${lit ? ' reached' : ''}` : ''
                }`}
                aria-disabled={!canAct || undefined}
                tabIndex={readOnly ? -1 : i === focusIndex ? 0 : -1}
                onClick={() => {
                  if (!canAct) return
                  if (state === 'available') onActivate?.()
                  else onErase?.()
                }}
                onKeyDown={e => !readOnly && onKey(e, i)}
              >
                <Mark
                  shape={
                    state === 'crossed'
                      ? 'cross'
                      : state === 'marked' || state === 'pending'
                        ? kind === 'cross'
                          ? 'cross'
                          : 'check'
                        : null
                  }
                  pending={state === 'pending'}
                  seed={`${label}-${i}`}
                />
              </button>
            </span>
          )
        })}
      </div>
    </div>
  )
}
