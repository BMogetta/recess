import { MotionConfig } from 'motion/react'
import { createContext, type ReactNode, useCallback, useContext, useMemo, useRef } from 'react'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'

// ---------------------------------------------------------------------------
// Card table registry
//
// Every card rendered by the kit has a stable `id`. When a card with the same
// id unmounts in one zone and mounts in another (hand -> discard, deck ->
// hand, board -> hand), the new instance measures where the old one was and
// flies from there (FLIP). Zones that hide identity (a face-down deck, an
// opponent's hand) register as named anchors so cards can enter from or
// leave toward them.
// ---------------------------------------------------------------------------

export interface AnchorInfo {
  el: HTMLElement
  /** Cards entering from this anchor start face-down (deck, opponent hand). */
  faceDown: boolean
}

export interface DropTarget {
  el: HTMLElement
  setActive: (active: boolean) => void
}

export interface LastSeen {
  rect: { left: number; top: number; width: number; height: number }
  /** Visual width of the card (layout width x scale) when it was last seen. */
  width: number
  at: number
}

export interface CardRegistry {
  /** Last rendered face state per card id. */
  faces: Map<string, boolean>
  /** Last rendered rotation per card id. */
  rotations: Map<string, number>
  /** Mounted instances per card id: instance key -> element. */
  live: Map<string, Map<string, HTMLElement>>
  /** Where a card was when its last instance unmounted. */
  lastSeen: Map<string, LastSeen>
  anchors: Map<string, AnchorInfo>
  drops: Map<string, DropTarget>
}

export type ReducedMotionSetting = 'user' | 'always' | 'never'

interface TableContextValue {
  registry: CardRegistry
  reducedMotion: ReducedMotionSetting
}

export function createCardRegistry(): CardRegistry {
  return {
    faces: new Map(),
    rotations: new Map(),
    live: new Map(),
    lastSeen: new Map(),
    anchors: new Map(),
    drops: new Map(),
  }
}

// Kit components also work outside a <CardTable>; they then share this
// module-level registry, which is enough for a single table on screen.
const fallbackRegistry = createCardRegistry()

const TableContext = createContext<TableContextValue | null>(null)

/** How long after an unmount a same-id mount still counts as a move. */
export const RELOCATION_WINDOW_MS = 400

interface CardTableProps {
  children: ReactNode
  /**
   * 'user' follows prefers-reduced-motion (default). 'always' / 'never'
   * force a mode, which the dev preview and tests use.
   */
  reducedMotion?: ReducedMotionSetting
}

/**
 * Scope for card flights. Wrap everything that shows cards of one game (hand,
 * table, opponents) so cards can travel between those zones.
 */
export function CardTable({ children, reducedMotion = 'user' }: CardTableProps) {
  const registryRef = useRef<CardRegistry | null>(null)
  if (!registryRef.current) registryRef.current = createCardRegistry()
  const value = useMemo(
    () => ({ registry: registryRef.current as CardRegistry, reducedMotion }),
    [reducedMotion],
  )
  return (
    <TableContext.Provider value={value}>
      <MotionConfig reducedMotion={reducedMotion}>{children}</MotionConfig>
    </TableContext.Provider>
  )
}

export function useCardRegistry(): CardRegistry {
  return useContext(TableContext)?.registry ?? fallbackRegistry
}

/** True when card motion should be replaced by instant changes. */
export function useReducedCardMotion(): boolean {
  const setting = useContext(TableContext)?.reducedMotion ?? 'user'
  const prefers = useReducedMotionPreference()
  if (setting === 'always') return true
  if (setting === 'never') return false
  return prefers
}

/**
 * Registers an element as a named anchor. Returns a ref callback. Passing no
 * name is a no-op so components can make anchoring optional.
 */
export function useAnchor(name: string | undefined, faceDown = false) {
  const registry = useCardRegistry()
  return useCallback(
    (el: HTMLElement | null) => {
      if (!name) return
      if (el) {
        registry.anchors.set(name, { el, faceDown })
      } else if (registry.anchors.get(name)?.el) {
        registry.anchors.delete(name)
      }
    },
    [registry, name, faceDown],
  )
}

/** Returns the name of the drop target under a viewport point, if any. */
export function findDropTarget(registry: CardRegistry, point: { x: number; y: number }) {
  for (const [name, target] of registry.drops) {
    const r = target.el.getBoundingClientRect()
    if (point.x >= r.left && point.x <= r.right && point.y >= r.top && point.y <= r.bottom) {
      return name
    }
  }
  return null
}
