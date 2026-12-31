import { useLayoutEffect, useRef, useState } from 'react'

type EscapeHandler = (e: KeyboardEvent) => void

// One Escape stack for every overlay layer (modals, popovers, panels): a
// single press closes only the newest open layer. Order is taken at render,
// which runs parent first, so a dialog and a popover mounted in the same
// commit still stack in tree order. Effects would run child first.
let layerSeq = 0
const layers = new Map<number, { current: EscapeHandler }>()

function topLayer(): { current: EscapeHandler } | undefined {
  let top = -1
  for (const order of layers.keys()) if (order > top) top = order
  return layers.get(top)
}

// Bubble phase on the document, after React has dispatched the key to the
// focused tree: a widget inside a layer that handles Escape itself (a menu,
// a card hand, IME composition) calls preventDefault and keeps it.
function handleKeyDown(e: KeyboardEvent) {
  if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return
  const layer = topLayer()
  if (!layer) return
  // A held key repeats keydown; one press closes one layer.
  if (e.repeat) {
    e.preventDefault()
    return
  }
  // Handled even when the layer ignores it (a pending confirmation), so a
  // layer underneath never closes in its place.
  e.preventDefault()
  layer.current(e)
}

/**
 * Registers an overlay layer that closes on Escape while it is mounted.
 * Only the topmost mounted layer receives the key. Mount the component only
 * while the overlay is open.
 */
export function useEscapeLayer(onEscape: EscapeHandler) {
  const [order] = useState(() => ++layerSeq)
  const handler = useRef(onEscape)
  // Committed props only: a render React throws away must not leave its
  // closure (a stale `pending`) behind.
  useLayoutEffect(() => {
    handler.current = onEscape
  })

  useLayoutEffect(() => {
    if (layers.size === 0) document.addEventListener('keydown', handleKeyDown)
    layers.set(order, handler)
    return () => {
      layers.delete(order)
      if (layers.size === 0) document.removeEventListener('keydown', handleKeyDown)
    }
  }, [order])
}
