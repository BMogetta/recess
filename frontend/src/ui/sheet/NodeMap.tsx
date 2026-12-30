import { motion } from 'motion/react'
import { type KeyboardEvent, useMemo, useRef, useState } from 'react'
import { useMotionScale, useReducedMotionPreference } from '@/hooks/useMotionPreference'
import { testId } from '@/utils/testId'
import { Mark } from './Mark'
import styles from './Sheet.module.css'
import type { MapNode, NodeMapProps, NodeState } from './types'

const NODE_TEXT: Record<NodeState, string> = {
  locked: 'locked',
  open: 'not reachable yet',
  available: 'available',
  visited: 'visited',
  current: 'you are here',
  pending: 'chosen this round',
}

const DIRECTIONS: Record<string, [number, number]> = {
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
}

/** Nearest node roughly in the pressed direction (within 60 degrees). */
function nearestInDirection(from: MapNode, nodes: MapNode[], [dx, dy]: [number, number]) {
  let best: MapNode | null = null
  let bestScore = Number.POSITIVE_INFINITY
  for (const n of nodes) {
    if (n.id === from.id) continue
    const vx = n.x - from.x
    const vy = n.y - from.y
    const dist = Math.hypot(vx, vy)
    const cos = (vx * dx + vy * dy) / (dist || 1)
    if (cos < 0.5) continue
    const score = dist * (2 - cos)
    if (score < bestScore) {
      bestScore = score
      best = n
    }
  }
  return best
}

/**
 * A map of nodes joined by paths, for crawl and exploration sheets.
 * Controlled: node and path states come from the game. Arrow keys move to
 * the nearest node in that direction, Enter chooses, Backspace undoes.
 */
export function NodeMap({
  label,
  height = 70,
  nodes,
  paths,
  readOnly = false,
  onActivate,
  onErase,
}: NodeMapProps) {
  const reduced = useReducedMotionPreference()
  const motionScale = useMotionScale()
  const byId = useMemo(() => new Map(nodes.map(n => [n.id, n])), [nodes])
  const [focusId, setFocusId] = useState<string | null>(null)
  const refs = useRef(new Map<string, HTMLButtonElement>())
  const actionable = (n: MapNode) => n.state === 'available' || n.state === 'pending'
  const roving =
    focusId && byId.has(focusId)
      ? focusId
      : (nodes.find(actionable) ?? nodes.find(n => n.state === 'current') ?? nodes[0])?.id

  function onKey(e: KeyboardEvent, node: MapNode) {
    const dir = DIRECTIONS[e.key]
    if (dir) {
      e.preventDefault()
      const next = nearestInDirection(node, nodes, dir)
      if (next) {
        setFocusId(next.id)
        refs.current.get(next.id)?.focus()
      }
    } else if ((e.key === 'Backspace' || e.key === 'Delete') && node.state === 'pending') {
      e.preventDefault()
      onErase?.(node)
    }
  }

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a map
    <div
      className={styles.map}
      style={{ aspectRatio: `100 / ${height}` }}
      role='group'
      aria-label={label}
      {...testId('sheet-map')}
    >
      <svg
        className={styles.mapPaths}
        viewBox={`0 0 100 ${height}`}
        preserveAspectRatio='none'
        aria-hidden='true'
      >
        {paths.map(p => {
          const a = byId.get(p.from)
          const b = byId.get(p.to)
          if (!a || !b) return null
          const inked = p.state === 'pending' || p.state === 'marked'
          return (
            <g key={p.id} data-path-state={p.state}>
              <line
                className={styles.pathBase}
                data-state={p.state}
                x1={a.x}
                y1={a.y}
                x2={b.x}
                y2={b.y}
              />
              {inked && (
                <motion.line
                  className={styles.pathInk}
                  data-pending={p.state === 'pending' || undefined}
                  x1={a.x}
                  y1={a.y}
                  x2={b.x}
                  y2={b.y}
                  initial={reduced ? false : { pathLength: 0 }}
                  animate={{ pathLength: 1 }}
                  transition={{
                    duration: reduced ? 0 : 0.45 * motionScale,
                    ease: [0.4, 0, 0.2, 1],
                  }}
                />
              )}
            </g>
          )
        })}
      </svg>
      {nodes.map(node => {
        const canAct = !readOnly && actionable(node)
        return (
          <button
            key={node.id}
            type='button'
            ref={el => {
              if (el) refs.current.set(node.id, el)
              else refs.current.delete(node.id)
            }}
            className={styles.node}
            data-state={node.state}
            data-label={node.labelPosition ?? 'below'}
            style={{ left: `${node.x}%`, top: `${(node.y / height) * 100}%` }}
            aria-label={`${node.label}, ${NODE_TEXT[node.state]}`}
            aria-disabled={!canAct || undefined}
            aria-current={node.state === 'current' ? 'location' : undefined}
            tabIndex={readOnly ? -1 : node.id === roving ? 0 : -1}
            onFocus={() => setFocusId(node.id)}
            onClick={() => canAct && onActivate?.(node)}
            onKeyDown={e => !readOnly && onKey(e, node)}
            {...testId(`map-node-${node.id}`)}
          >
            {node.icon && (
              <span className={styles.nodeIcon} aria-hidden='true'>
                {node.icon}
              </span>
            )}
            <Mark
              shape={
                node.state === 'visited' ? 'check' : node.state === 'pending' ? 'circle' : null
              }
              pending={node.state === 'pending'}
              seed={node.id}
            />
            <span className={styles.nodeLabel} aria-hidden='true'>
              {node.label}
            </span>
          </button>
        )
      })}
    </div>
  )
}
