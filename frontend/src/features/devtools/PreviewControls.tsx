import { type ReactNode, useId, useState } from 'react'
import { createPortal } from 'react-dom'
import { useEscapeLayer } from '@/ui/escapeStack'
import {
  loadStored,
  placePanel,
  readViewport,
  type Size,
  saveStored,
  useFloatingWindow,
} from '@/ui/floating'
import { Icon } from '@/ui/icons'
import { testId } from '@/utils/testId'
import styles from './PreviewControls.module.css'

/** localStorage keys of the button's position and of whether its panel is open. */
export const PREVIEW_CONTROLS_KEY = 'recess:dev:preview-controls'
export const PREVIEW_CONTROLS_OPEN_KEY = 'recess:dev:preview-controls:open'

const BUTTON: Size = { width: 40, height: 40 }
// Presses shorter than this stay clicks on the button.
const DRAG_THRESHOLD = 4
const GAP = 8
const PANEL_MAX_WIDTH = 512

const asBoolean = (v: unknown) => (typeof v === 'boolean' ? v : null)

/**
 * Dev-only controls of the preview pages, out of the page's layout: a
 * floating button above everything (modals and toasts too) that can be
 * dragged anywhere, or moved with the arrow keys, and opens a small panel
 * with the preview's controls. Position and open state stay on the device,
 * so the page under it renders exactly as in the real app.
 */
export function PreviewControls({ children }: { children: ReactNode }) {
  const panelId = useId()
  const [open, setOpenState] = useState(
    () => loadStored(PREVIEW_CONTROLS_OPEN_KEY, asBoolean) ?? false,
  )
  const win = useFloatingWindow({
    storageKey: PREVIEW_CONTROLS_KEY,
    // Left edge, halfway down: clear of the navbar, the hand and the
    // Friends button in the corners.
    initial: vp => ({ ...BUTTON, x: GAP, y: Math.round(vp.height / 2 - BUTTON.height / 2) }),
    minSize: BUTTON,
    dragThreshold: DRAG_THRESHOLD,
  })

  function setOpen(next: boolean) {
    setOpenState(next)
    saveStored(PREVIEW_CONTROLS_OPEN_KEY, next)
  }

  const placement = placePanel(win.rect, readViewport(), GAP, PANEL_MAX_WIDTH)

  return createPortal(
    <>
      <button
        type='button'
        className={styles.toggle}
        style={{ left: win.rect.x, top: win.rect.y }}
        data-dragging={win.dragging || undefined}
        aria-label='Preview controls'
        title='Preview controls (drag or arrow keys to move)'
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        {...win.handleProps}
        onClick={() => {
          if (!win.consumeDrag()) setOpen(!open)
        }}
        {...testId('preview-controls-btn')}
      >
        <Icon name='controls' />
      </button>
      {open && (
        <ControlsPanel onEscape={() => setOpen(false)}>
          <section
            id={panelId}
            className={styles.panel}
            aria-label='Preview controls'
            style={{
              left: placement.x,
              width: placement.width,
              top: placement.top,
              bottom: placement.bottom,
              maxHeight: placement.maxHeight,
            }}
            {...testId('preview-controls')}
          >
            {children}
          </section>
        </ControlsPanel>
      )}
    </>,
    document.body,
  )
}

/** Closes the open panel on Escape, as the topmost overlay layer. */
function ControlsPanel({ onEscape, children }: { onEscape: () => void; children: ReactNode }) {
  useEscapeLayer(onEscape)
  return children
}

/** One labelled row of the preview controls panel. */
export function PreviewControlRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className={styles.row}>
      {/* The control inside carries the same name for assistive tech. */}
      <span className={styles.rowLabel} aria-hidden='true'>
        {label}
      </span>
      {children}
    </div>
  )
}
