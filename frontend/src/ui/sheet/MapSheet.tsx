import { type CSSProperties, type KeyboardEvent, useId, useMemo, useRef } from 'react'
import { testId } from '@/utils/testId'
import styles from './Map.module.css'
import { Mark } from './Mark'
import {
  conditionText,
  conditionWords,
  connectedIds,
  mapEdges,
  sharedEdge,
  walkOrder,
} from './mapGraph'
import { markShapeFor, STATE_TEXT } from './SheetGrid'
import type { MapBlock, MapRoom, MapSheetProps, MapSpace } from './types'

function listNames(names: string[]): string {
  if (names.length <= 1) return names.join('')
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
}

/** Accessible name: name, type, value or condition, icons, connections, state. */
export function mapSpaceLabel(space: MapSpace, connections: string[]): string {
  const parts = [space.type ? `${space.name}, ${space.type}` : space.name]
  if (space.kind === 'room') {
    if (space.condition) parts.push(`condition ${conditionWords(space.condition)}`)
    else if (space.value !== undefined) parts.push(`value ${space.value}`)
    if (space.reward) parts.push(`reward ${space.reward.label}`)
    if (space.action) {
      const dice = space.action.dice
        ? ` with ${space.action.dice} ${space.action.dice === 1 ? 'die' : 'dice'}`
        : ''
      parts.push(`action ${space.action.label}${dice}`)
    }
  } else {
    parts.push(`accepts ${listNames(space.accepts.map(String)).replace(/ and /, ' or ')}`)
    parts.push(`health ${space.marked + (space.pending ?? 0)} of ${space.health} marked`)
    if (space.reward) parts.push(`reward ${space.reward}`)
  }
  if (connections.length > 0) parts.push(`connects to ${listNames(connections)}`)
  parts.push(STATE_TEXT[space.state])
  return parts.join(', ')
}

const SPATIAL: Record<string, [number, number]> = {
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
}

const center = (s: MapSpace) => ({ x: s.x + s.w / 2, y: s.y + s.h / 2 })

function nearestInDirection(from: MapSpace, spaces: MapSpace[], [dx, dy]: [number, number]) {
  const a = center(from)
  let best: MapSpace | null = null
  let bestScore = Number.POSITIVE_INFINITY
  for (const s of spaces) {
    if (s.id === from.id) continue
    const b = center(s)
    const vx = b.x - a.x
    const vy = b.y - a.y
    const dist = Math.hypot(vx, vy)
    const cos = (vx * dx + vy * dy) / (dist || 1)
    if (cos < 0.5) continue
    const score = dist * (2 - cos)
    if (score < bestScore) {
      bestScore = score
      best = s
    }
  }
  return best
}

const actionable = (s: MapSpace) => s.state === 'available' || s.state === 'pending'

/**
 * A connected exploration map: rooms of any size and multi-box blocks, joined
 * only by declared neighbours. Connections show as openings in the shared
 * dashed border, or as a connector line when the spaces do not touch.
 */
export function MapSheet({
  label,
  spaces,
  width,
  height,
  startId,
  readOnly = false,
  onActivate,
  onErase,
}: MapSheetProps) {
  const helpId = useId()
  const refs = useRef(new Map<string, HTMLButtonElement>())
  const edges = useMemo(() => mapEdges(spaces), [spaces])
  const byId = useMemo(() => new Map(spaces.map(s => [s.id, s])), [spaces])
  const order = useMemo(() => walkOrder(spaces, edges, startId), [spaces, edges, startId])

  const links = edges.map(e => {
    const a = byId.get(e.a) as MapSpace
    const b = byId.get(e.b) as MapSpace
    const seg = sharedEdge(a, b)
    return { ...e, seg, ca: center(a), cb: center(b) }
  })

  function onKey(e: KeyboardEvent, space: MapSpace) {
    if (e.key in SPATIAL) {
      e.preventDefault()
      const next = nearestInDirection(space, spaces, SPATIAL[e.key])
      if (next) refs.current.get(next.id)?.focus()
    } else if ((e.key === 'Backspace' || e.key === 'Delete') && space.state === 'pending') {
      e.preventDefault()
      onErase?.(space)
    }
  }

  const pct = (v: number, of: number) => `${(v / of) * 100}%`
  // Keep the smallest room at least ~44px wide: the map scrolls inside its area below that.
  const minSide = Math.min(...spaces.map(s => Math.min(s.w, s.h)))
  const minWidth = `${Math.ceil((width / minSide) * 44)}px`

  return (
    <div className={styles.scroller}>
      <p id={helpId} className={styles.srOnly}>
        Tab follows the connections from the start. Arrow keys move to the nearest space in that
        direction. Enter or Space marks, Backspace or Delete erases this round&apos;s mark.
      </p>
      {/* biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a map */}
      <div
        className={styles.map}
        style={{ aspectRatio: `${width} / ${height}`, minWidth } as CSSProperties}
        role='group'
        aria-label={label}
        aria-describedby={helpId}
        {...testId('map-sheet')}
      >
        {/* Connector lines for connected spaces that do not touch, under the rooms. */}
        <svg
          className={styles.under}
          viewBox={`0 0 ${width} ${height}`}
          preserveAspectRatio='none'
          aria-hidden='true'
        >
          {links
            .filter(l => !l.seg)
            .map(l => (
              <line
                key={`${l.a}|${l.b}`}
                className={styles.connector}
                x1={l.ca.x}
                y1={l.ca.y}
                x2={l.cb.x}
                y2={l.cb.y}
                {...testId(`connector-${l.a}-${l.b}`)}
              />
            ))}
        </svg>

        {order.map(id => {
          const space = byId.get(id) as MapSpace
          const connections = connectedIds(id, edges).map(n => byId.get(n)?.name ?? n)
          const canAct = !readOnly && actionable(space)
          return (
            <button
              key={id}
              type='button'
              ref={el => {
                if (el) refs.current.set(id, el)
                else refs.current.delete(id)
              }}
              className={space.kind === 'block' ? styles.block : styles.room}
              style={{
                left: pct(space.x, width),
                top: pct(space.y, height),
                width: pct(space.w, width),
                height: pct(space.h, height),
              }}
              data-state={space.state}
              data-variant={space.kind === 'room' ? (space.variant ?? 'plain') : undefined}
              data-size={space.kind === 'block' ? (space.size ?? 'regular') : undefined}
              aria-label={mapSpaceLabel(space, connections)}
              aria-disabled={!canAct || undefined}
              tabIndex={readOnly ? -1 : 0}
              onClick={() => canAct && onActivate?.(space)}
              onKeyDown={e => !readOnly && onKey(e, space)}
              {...testId(`map-space-${id}`)}
            >
              {space.kind === 'room' ? <RoomFace room={space} /> : <BlockFace block={space} />}
            </button>
          )
        })}

        {/* Openings: gaps cut into the shared dashed border, drawn above the rooms. */}
        <svg
          className={styles.over}
          viewBox={`0 0 ${width} ${height}`}
          preserveAspectRatio='none'
          aria-hidden='true'
        >
          {links
            .filter(l => l.seg)
            .map(l => {
              const s = l.seg as NonNullable<typeof l.seg>
              const vertical = s.x1 === s.x2
              const len = vertical ? s.y2 - s.y1 : s.x2 - s.x1
              const gap = Math.min(len * 0.5, 1.2)
              const mid = vertical ? (s.y1 + s.y2) / 2 : (s.x1 + s.x2) / 2
              const t = 0.16
              return (
                <g
                  key={`${l.a}|${l.b}`}
                  className={styles.opening}
                  {...testId(`opening-${l.a}-${l.b}`)}
                >
                  {vertical ? (
                    <>
                      <rect
                        className={styles.gap}
                        x={s.x1 - t / 2}
                        y={mid - gap / 2}
                        width={t}
                        height={gap}
                      />
                      <line
                        className={styles.jamb}
                        x1={s.x1 - t}
                        y1={mid - gap / 2}
                        x2={s.x1 + t}
                        y2={mid - gap / 2}
                      />
                      <line
                        className={styles.jamb}
                        x1={s.x1 - t}
                        y1={mid + gap / 2}
                        x2={s.x1 + t}
                        y2={mid + gap / 2}
                      />
                    </>
                  ) : (
                    <>
                      <rect
                        className={styles.gap}
                        x={mid - gap / 2}
                        y={s.y1 - t / 2}
                        width={gap}
                        height={t}
                      />
                      <line
                        className={styles.jamb}
                        x1={mid - gap / 2}
                        y1={s.y1 - t}
                        x2={mid - gap / 2}
                        y2={s.y1 + t}
                      />
                      <line
                        className={styles.jamb}
                        x1={mid + gap / 2}
                        y1={s.y1 - t}
                        x2={mid + gap / 2}
                        y2={s.y1 + t}
                      />
                    </>
                  )}
                </g>
              )
            })}
        </svg>
      </div>
    </div>
  )
}

function RoomFace({ room }: { room: MapRoom }) {
  const shape = markShapeFor({ state: room.state, kind: 'check' })
  return (
    <>
      {/* Value and mark side by side, so a mark never hides the printed value. */}
      <span className={styles.face} aria-hidden='true' data-marked={shape ? 'true' : undefined}>
        {room.condition ? (
          <span className={styles.condition} data-condition={room.condition.kind}>
            {conditionText(room.condition)}
          </span>
        ) : (
          room.value !== undefined && <span className={styles.value}>{room.value}</span>
        )}
        {shape && (
          <span className={styles.markSlot}>
            <Mark shape={shape} pending={room.state === 'pending'} seed={room.id} />
          </span>
        )}
      </span>
      {room.reward && (
        <span className={styles.reward} aria-hidden='true'>
          {room.reward.icon}
        </span>
      )}
      {room.action && (
        <span className={styles.action} aria-hidden='true'>
          {room.action.icon}
          {room.action.dice ? <span className={styles.diceBadge}>{room.action.dice}</span> : null}
        </span>
      )}
    </>
  )
}

function BlockFace({ block }: { block: MapBlock }) {
  const pending = block.pending ?? 0
  return (
    <span className={styles.blockInner} aria-hidden='true'>
      <span className={styles.blockName}>{block.name}</span>
      {block.illustration && <span className={styles.blockArt}>{block.illustration}</span>}
      <span className={styles.accepts}>
        {block.accepts.map(v => (
          <span key={String(v)} className={styles.acceptChip}>
            {v}
          </span>
        ))}
      </span>
      <span className={styles.health} data-columns={block.columns ?? 1}>
        {Array.from({ length: block.health }, (_, i) => {
          const state =
            i < block.marked ? 'marked' : i < block.marked + pending ? 'pending' : 'empty'
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: health boxes are positional
            <span key={i} className={styles.healthBox} data-state={state} data-health-box={i}>
              <Mark
                shape={state === 'empty' ? null : 'cross'}
                pending={state === 'pending'}
                seed={`${block.id}-${i}`}
              />
            </span>
          )
        })}
      </span>
      {block.reward && <span className={styles.blockReward}>{block.reward}</span>}
    </span>
  )
}
