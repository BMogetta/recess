import { createEvent, fireEvent } from '@testing-library/react'

/** Fires a pointer event at client coordinates (jsdom's PointerEvent ignores them in init). */
export function pointer(
  type: 'pointerDown' | 'pointerMove' | 'pointerUp' | 'pointerCancel',
  el: Element,
  x: number,
  y: number,
  id = 1,
) {
  const event = createEvent[type](el, { pointerId: id, button: 0, isPrimary: true })
  Object.defineProperties(event, {
    clientX: { value: x },
    clientY: { value: y },
    pointerId: { value: id },
    button: { value: 0 },
  })
  fireEvent(el, event)
}
