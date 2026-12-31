import {
  type AnimationPlaybackControls,
  animate,
  type HTMLMotionProps,
  motion,
  useMotionValue,
} from 'motion/react'
import {
  type CSSProperties,
  type ReactNode,
  type Ref,
  useCallback,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { scaleTransition, useMotionScale } from '@/hooks/useMotionPreference'
import { HintMarker, hintTargetClass } from '@/ui/hints/HintMarker'
import { offsetToScreenPoint, readPlane } from '@/ui/plane'
import {
  centerDelta,
  drawSpring,
  flightSpring,
  poseSpring,
  rectCenter,
  reflowSpring,
} from './animations'
import { Card } from './Card'
import styles from './TableCard.module.css'
import {
  type CardRegistry,
  findDropTarget,
  type LastSeen,
  RELOCATION_WINDOW_MS,
  useCardRegistry,
  useReducedCardMotion,
} from './table'
import type { CardProps, CardSize } from './types'

export interface CardPose {
  x?: number
  y?: number
  rotate?: number
  scale?: number
}

export interface TableCardDrag {
  /** Return true when the drop was accepted (the card is being played). */
  onDrop: (target: string | null, point: { x: number; y: number }) => boolean
  /** Drag a disabled card too (reordering a hand moves blocked cards as well). */
  allowDisabled?: boolean
}

export interface TableCardProps {
  id: string
  front: ReactNode
  back?: ReactNode
  faceDown?: boolean
  size?: CardSize
  pose?: CardPose
  /** Stacking order in the zone; a string takes a z-index token. */
  zIndex?: number | string
  enterFrom?: string
  exitTo?: string
  disabled?: boolean
  selected?: boolean
  label?: string
  /** Move hint: dashed outline and badge, travelling with the card's pose. */
  hint?: boolean
  onActivate?: () => void
  buttonProps?: CardProps['buttonProps']
  slotProps?: Omit<HTMLMotionProps<'div'>, 'ref' | 'style' | 'layout'>
  slotStyle?: CSSProperties
  drag?: TableCardDrag
  decorate?: (card: ReactNode) => ReactNode
  caption?: ReactNode
  className?: string
  ref?: Ref<HTMLDivElement>
}

type Rect = LastSeen['rect']

const now = () => performance.now()

/**
 * On-screen scale of an element's coordinate space relative to the viewport:
 * not 1 inside a scaled ancestor (a zoomed BoardStage). Measured on elements
 * without a rotation of their own, so width ratio is the scale.
 */
function screenScale(el: HTMLElement | null): number {
  if (!el || el.offsetWidth === 0) return 1
  const s = el.getBoundingClientRect().width / el.offsetWidth
  return s > 0 && Number.isFinite(s) ? s : 1
}

/**
 * Offset, in the element's own transform space, that centres it on a screen
 * rect, and the on-screen scale of its space once there. Flat, that is the
 * screen delta over the ancestors' scale. On a tilted table the element lies
 * on a plane in perspective: the target is mapped back onto that plane, so
 * the flight starts exactly over it and at its size.
 */
function offsetTo(el: HTMLElement, target: Rect): { x: number; y: number; scale: number } {
  const box = el.getBoundingClientRect()
  const plane = readPlane(el)
  if (plane) {
    const o = offsetToScreenPoint(plane, box, el.offsetWidth, rectCenter(target))
    // A target at or above the plane's horizon has no point on the plane in
    // front of the viewer: fall back to the flat estimate.
    if (Number.isFinite(o.x) && Number.isFinite(o.y) && o.scale > 0.05 && o.scale < 20) return o
  }
  const k = screenScale(el)
  const d = centerDelta(box, target)
  return { x: d.x / k, y: d.y / k, scale: k }
}

/** The element's own transform scale (a hand card grown on hover or focus). */
function ownScale(el: HTMLElement): number {
  if (typeof DOMMatrixReadOnly === 'undefined') return 1
  const t = getComputedStyle(el).transform
  if (!t || t === 'none') return 1
  try {
    const m = new DOMMatrixReadOnly(t)
    const s = Math.hypot(m.a, m.b)
    return s > 0 && Number.isFinite(s) ? s : 1
  } catch {
    return 1
  }
}

function snapshot(el: HTMLElement): { rect: Rect; width: number } {
  const r = el.getBoundingClientRect()
  return {
    rect: { left: r.left, top: r.top, width: r.width, height: r.height },
    // Visual width: the pose may be rotated, so scale its layout width by
    // its parent's on-screen scale and its own pose scale instead of
    // reading the rotated rect. A card played while inspected flies from
    // the size the player was looking at.
    width: el.offsetWidth * screenScale(el.parentElement) * ownScale(el),
  }
}

function otherLiveElement(registry: CardRegistry, id: string, self: string): HTMLElement | null {
  const instances = registry.live.get(id)
  if (!instances) return null
  for (const [key, el] of instances) {
    if (key !== self && el.isConnected) return el
  }
  return null
}

/** Drops per-card memory for cards that left the table long enough ago. */
function pruneExpired(registry: CardRegistry) {
  const cutoff = now() - RELOCATION_WINDOW_MS
  const claimMap = claimsFor(registry)
  for (const [id, seen] of registry.lastSeen) {
    if (seen.at < cutoff && !registry.live.has(id)) {
      registry.lastSeen.delete(id)
      registry.faces.delete(id)
      registry.rotations.delete(id)
      claimMap.delete(id)
    }
  }
}

function recentlySeen(registry: CardRegistry, id: string): LastSeen | null {
  const seen = registry.lastSeen.get(id)
  if (!seen || now() - seen.at > RELOCATION_WINDOW_MS) return null
  return seen
}

/** Width of one card inside an anchor (an anchor may hold a whole fan). */
function anchorCardWidth(el: HTMLElement): number {
  const card = el.querySelector<HTMLElement>('[data-card-pose]')
  if (card) return card.offsetWidth * screenScale(card.parentElement)
  return el.offsetWidth * screenScale(el)
}

// Claims made during render, so an exiting instance elsewhere can tell that
// its card is moving rather than leaving the table.
const claims = new WeakMap<CardRegistry, Map<string, { key: string; at: number }>>()

function claimsFor(registry: CardRegistry) {
  let m = claims.get(registry)
  if (!m) {
    m = new Map()
    claims.set(registry, m)
  }
  return m
}

/**
 * The unit every kit zone renders. Owns a card's journey: it flies in from
 * wherever the same card id was last seen (or from an anchor), animates pose
 * changes, and on exit either vanishes (the card reappeared elsewhere) or
 * flies to its exit anchor.
 */
export function TableCard({
  id,
  front,
  back,
  faceDown = false,
  size = 'md',
  pose,
  zIndex = 0,
  enterFrom,
  exitTo,
  disabled,
  selected,
  label,
  hint = false,
  onActivate,
  buttonProps,
  slotProps,
  slotStyle,
  drag,
  decorate,
  caption,
  className,
  ref,
}: TableCardProps) {
  const registry = useCardRegistry()
  const reduced = useReducedCardMotion()
  const motionScale = useMotionScale()
  const instanceKey = useId()
  const slotRef = useRef<HTMLDivElement | null>(null)
  const flightRef = useRef<HTMLDivElement | null>(null)
  const poseRef = useRef<HTMLDivElement | null>(null)
  const fx = useMotionValue(0)
  const fy = useMotionValue(0)
  const fs = useMotionValue(1)
  const [flying, setFlying] = useState(false)
  const [dragging, setDragging] = useState(false)
  const draggedRef = useRef(false)
  const exitToRef = useRef(exitTo)
  exitToRef.current = exitTo

  const target = {
    x: pose?.x ?? 0,
    y: pose?.y ?? 0,
    rotate: pose?.rotate ?? 0,
    scale: pose?.scale ?? 1,
  }

  // Read once, before any effect of this commit runs: where was this card?
  const [origin] = useState(() => {
    const claimMap = claimsFor(registry)
    const hasPrev =
      otherLiveElement(registry, id, instanceKey) !== null || recentlySeen(registry, id) !== null
    claimMap.set(id, { key: instanceKey, at: now() })
    const anchor = enterFrom ? registry.anchors.get(enterFrom) : undefined
    let face = faceDown
    if (hasPrev) face = registry.faces.get(id) ?? faceDown
    else if (anchor) face = anchor.faceDown
    let enter: 'move' | 'anchor' | 'fresh' = 'fresh'
    if (hasPrev) enter = 'move'
    else if (anchor?.el.isConnected) enter = 'anchor'
    return {
      enter,
      face,
      rotate: hasPrev ? (registry.rotations.get(id) ?? target.rotate) : target.rotate,
      // Neither a previous position nor an anchor: plain fade-in.
      plain: !hasPrev && !(anchor?.el.isConnected ?? false),
    }
  })

  // A card drawn from a face-down anchor (a deck) travels face-down and only
  // turns over once it lands, so the draw reads as "picked up, then looked
  // at" instead of a face flashing mid-flight.
  const [holdFaceDown, setHoldFaceDown] = useState(
    () => origin.enter === 'anchor' && origin.face && !faceDown && !reduced,
  )
  const shownFaceDown = faceDown || holdFaceDown

  // Keep the registry current so the next instance of this card starts from
  // exactly how this one looks.
  useLayoutEffect(() => {
    registry.faces.set(id, shownFaceDown)
    registry.rotations.set(id, target.rotate)
  })

  // Mount-only: later prop changes animate through `pose`, not a new flight.
  // biome-ignore lint/correctness/useExhaustiveDependencies: mount-only effect
  useLayoutEffect(() => {
    const poseEl = poseRef.current
    const flightEl = flightRef.current
    if (!poseEl || !flightEl) return

    let source: { rect: Rect; width: number } | null = null
    const other = otherLiveElement(registry, id, instanceKey)
    if (other) source = snapshot(other)
    if (!source) {
      const seen = recentlySeen(registry, id)
      if (seen) source = { rect: seen.rect, width: seen.width }
    }
    if (!source && enterFrom) {
      const anchor = registry.anchors.get(enterFrom)
      if (anchor?.el.isConnected) {
        const r = anchor.el.getBoundingClientRect()
        source = {
          rect: { left: r.left, top: r.top, width: r.width, height: r.height },
          width: anchorCardWidth(anchor.el),
        }
      }
    }

    pruneExpired(registry)
    let instances = registry.live.get(id)
    if (!instances) {
      instances = new Map()
      registry.live.set(id, instances)
    }
    instances.set(instanceKey, poseEl)

    const controls: AnimationPlaybackControls[] = []
    let firstFrame = true
    const raf = requestAnimationFrame(() => {
      firstFrame = false
    })

    if (source && !reduced) {
      const mine = flightEl.getBoundingClientRect()
      // The flight transform is in this card's own space, which a zoomed
      // ancestor scales and a tilted table puts in perspective.
      const from = offsetTo(flightEl, source.rect)
      const d = centerDelta(mine, source.rect)
      const scale =
        source.width > 0 && poseEl.offsetWidth > 0
          ? source.width / (poseEl.offsetWidth * from.scale)
          : 1
      fx.set(from.x)
      fy.set(from.y)
      fs.set(Math.min(3, Math.max(0.3, scale)))
      const travels = Math.abs(d.x) > 1 || Math.abs(d.y) > 1
      if (travels) setFlying(true)
      // Nothing to watch travel: show the face right away.
      else setHoldFaceDown(false)
      const spring = scaleTransition(
        origin.enter === 'anchor' ? drawSpring : flightSpring,
        motionScale,
      )
      controls.push(animate(fx, 0, spring), animate(fy, 0, spring), animate(fs, 1, spring))
      Promise.all(controls).then(() => {
        setFlying(false)
        setHoldFaceDown(false)
      })
    } else {
      setHoldFaceDown(false)
    }

    return () => {
      cancelAnimationFrame(raf)
      // Within the mount frame nothing has painted yet, so the card is still
      // visually at its source (this happens on StrictMode's re-mount).
      // A card that never travelled and unmounts within its first frame
      // (StrictMode's re-mount) leaves no trace, so the re-mount still
      // enters from its anchor.
      if (source || !firstFrame) {
        const seen = firstFrame && source ? source : snapshot(poseEl)
        registry.lastSeen.set(id, { ...seen, at: now() })
      }
      const live = registry.live.get(id)
      live?.delete(instanceKey)
      if (live && live.size === 0) registry.live.delete(id)
      for (const c of controls) c.stop()
    }
  }, [])

  // `custom` comes from the parent AnimatePresence at exit time; `plain`
  // asks for a quiet fade (for example a card scrolling out of a pile's
  // visible window rather than leaving the table); `exitTo` overrides the
  // card's own exit anchor (for example a pile cleared back into the deck).
  const resolveExit = useCallback(
    (custom?: { plain?: boolean; exitTo?: string }) => {
      const claim = claimsFor(registry).get(id)
      const movedElsewhere =
        (claim && claim.key !== instanceKey && now() - claim.at < RELOCATION_WINDOW_MS) ||
        otherLiveElement(registry, id, instanceKey) !== null
      if (movedElsewhere) {
        return { opacity: 0, transition: { duration: 0 } }
      }
      const anchorName = custom?.plain ? undefined : (custom?.exitTo ?? exitToRef.current)
      const anchor = anchorName ? registry.anchors.get(anchorName) : undefined
      const el = slotRef.current
      if (!reduced && anchor?.el.isConnected && el) {
        const to = offsetTo(el, anchor.el.getBoundingClientRect())
        const w = anchorCardWidth(anchor.el)
        const s =
          el.offsetWidth > 0 ? Math.min(2, Math.max(0.3, w / (el.offsetWidth * to.scale))) : 1
        return {
          x: to.x,
          y: to.y,
          scale: s,
          opacity: [1, 1, 0],
          transition: scaleTransition(
            { ...flightSpring, opacity: { duration: 0.5, times: [0, 0.75, 1] } },
            motionScale,
          ),
        }
      }
      return {
        opacity: 0,
        scale: 0.86,
        y: 14,
        transition: { duration: reduced ? 0 : 0.22 * motionScale },
      }
    },
    [registry, id, instanceKey, reduced, motionScale],
  )

  const setSlotRef = useCallback(
    (el: HTMLDivElement | null) => {
      slotRef.current = el
      if (typeof ref === 'function') ref(el)
      else if (ref) (ref as { current: HTMLDivElement | null }).current = el
    },
    [ref],
  )

  const handleActivate = onActivate
    ? () => {
        if (draggedRef.current) {
          draggedRef.current = false
          return
        }
        onActivate()
      }
    : undefined

  const card = (
    <Card
      front={front}
      back={back}
      faceDown={shownFaceDown}
      initialFaceDown={origin.face}
      disabled={disabled}
      selected={selected}
      size={size}
      label={label}
      hoverLift={false}
      onClick={handleActivate}
      buttonProps={buttonProps}
    />
  )

  const raised = flying || dragging
  const plainEnter = origin.plain && !reduced

  return (
    <motion.div
      ref={setSlotRef}
      className={[styles.slot, className].filter(Boolean).join(' ')}
      data-flying={raised || undefined}
      data-enter={origin.enter}
      layout='position'
      style={{ ...slotStyle, zIndex: raised ? 'var(--z-dropdown)' : zIndex }}
      variants={{ exit: resolveExit }}
      initial={plainEnter ? { opacity: 0, scale: 0.9, y: 12 } : false}
      animate={{ opacity: 1, scale: 1, y: 0 }}
      exit='exit'
      transition={scaleTransition({ ...poseSpring, layout: reflowSpring }, motionScale)}
      {...slotProps}
    >
      <motion.div
        ref={flightRef}
        className={styles.flight}
        style={{ x: fx, y: fy, scale: fs }}
        drag={drag && (!disabled || drag.allowDisabled) ? true : undefined}
        dragMomentum={false}
        dragElastic={0.6}
        onDragStart={() => {
          draggedRef.current = true
          setDragging(true)
          // Grabbing a card mid-flight stops its flight animation, whose
          // promise then never settles: end the flight state here instead.
          setFlying(false)
          setHoldFaceDown(false)
        }}
        onDrag={(event: PointerEvent) => {
          const over = findDropTarget(registry, { x: event.clientX, y: event.clientY })
          for (const [name, t] of registry.drops) t.setActive(name === over)
        }}
        onDragEnd={(event: PointerEvent) => {
          setDragging(false)
          for (const t of registry.drops.values()) t.setActive(false)
          const point = { x: event.clientX, y: event.clientY }
          const accepted = drag?.onDrop(findDropTarget(registry, point), point) ?? false
          if (!accepted) {
            animate(fx, 0, scaleTransition(poseSpring, motionScale))
            animate(fy, 0, scaleTransition(poseSpring, motionScale))
          }
          // A click may still follow pointerup; let it through on the next tick.
          window.setTimeout(() => {
            draggedRef.current = false
          }, 0)
        }}
      >
        <motion.div
          ref={poseRef}
          className={hint ? `${styles.pose} ${hintTargetClass}` : styles.pose}
          data-card-pose=''
          data-size={size}
          data-hint={hint || undefined}
          initial={{ ...target, rotate: origin.rotate }}
          animate={target}
          // Reduced motion: pose changes (a hand card growing on focus) jump
          // to their end state instead of springing there.
          transition={reduced ? { duration: 0 } : scaleTransition(poseSpring, motionScale)}
        >
          {decorate ? decorate(card) : card}
          {hint && <HintMarker />}
        </motion.div>
      </motion.div>
      {caption}
    </motion.div>
  )
}
