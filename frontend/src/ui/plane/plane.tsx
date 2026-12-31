import styles from './PlaneProbes.module.css'
import { type Plane, type Point, planeFromQuad } from './planeMath'

/** Marks the element that carries a plane's transform (the tilted table). */
export const PLANE_ATTR = 'data-table-plane'

const CORNERS = ['tl', 'tr', 'br', 'bl'] as const

/**
 * Corner markers for a plane. Render them as direct children of the element
 * marked with `PLANE_ATTR`. They are only read while that element has a
 * transform, which also makes it their containing block.
 */
export function PlaneProbes() {
  return (
    <>
      {CORNERS.map(c => (
        <span key={c} className={styles.probe} data-plane-probe={c} aria-hidden='true' />
      ))}
    </>
  )
}

/**
 * The transformed plane an element lies on, or null when there is none: no
 * plane ancestor, a plane without a transform (the flat table, where plain
 * client offsets are exact), or no layout yet.
 */
export function readPlane(el: Element | null | undefined): Plane | null {
  const host = el?.closest<HTMLElement>(`[${PLANE_ATTR}]`)
  if (!host) return null
  const transform = getComputedStyle(host).transform
  if (!transform || transform === 'none') return null
  const corners: Point[] = []
  for (const c of CORNERS) {
    const probe = host.querySelector(`:scope > [data-plane-probe="${c}"]`)
    if (!probe) return null
    const r = probe.getBoundingClientRect()
    corners.push({ x: r.left, y: r.top })
  }
  const [tl, tr, br, bl] = corners
  // Probes sit on the padding box, so local pixels count from its corner.
  return planeFromQuad({ width: host.clientWidth, height: host.clientHeight }, [tl, tr, br, bl])
}
