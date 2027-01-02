import styles from './FloatingResizeHandles.module.css'
import type { ResizeEdge } from './floatingMath'
import type { FloatingWindow } from './useFloatingWindow'

const EDGES: readonly ResizeEdge[] = ['e', 's', 'se']

/**
 * Pointer grips on the right edge, the bottom edge and the bottom-right
 * corner of a floating window. They are pointer-only: the keyboard resizes
 * with Shift + arrows on the window's handle, so the grips stay out of the
 * tab order and the accessibility tree. The window needs `position: fixed`
 * (or relative) for them to sit on its edges.
 */
export function FloatingResizeHandles({ window: win }: { window: FloatingWindow }) {
  return (
    <>
      {EDGES.map(edge => (
        <span
          key={edge}
          className={styles.grip}
          data-edge={edge}
          aria-hidden='true'
          {...win.resizeProps(edge)}
        />
      ))}
    </>
  )
}
