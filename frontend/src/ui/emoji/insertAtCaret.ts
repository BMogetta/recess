import { type RefObject, useCallback, useLayoutEffect, useRef } from 'react'

export interface CaretInsertResult {
  value: string
  /** Caret position right after the inserted text. */
  caret: number
}

/**
 * Replaces the selection [start, end) of `value` with `text`. Returns null
 * when the result would exceed `maxLength`, counted in UTF-16 code units
 * like the input's own maxlength attribute.
 */
export function insertAtCaret(
  value: string,
  start: number | null,
  end: number | null,
  text: string,
  maxLength?: number,
): CaretInsertResult | null {
  const from = clamp(start ?? value.length, value.length)
  const to = Math.max(from, clamp(end ?? from, value.length))
  const next = value.slice(0, from) + text + value.slice(to)
  if (maxLength !== undefined && maxLength >= 0 && next.length > maxLength) return null
  return { value: next, caret: from + text.length }
}

function clamp(n: number, max: number) {
  return Math.min(Math.max(n, 0), max)
}

/**
 * Inserts text at the caret of a controlled input, then puts focus back on
 * the input with the caret right after the insertion. The selection survives
 * the input losing focus to a picker, so the caret is read at insert time.
 */
export function useInsertAtCaret(
  inputRef: RefObject<HTMLInputElement | HTMLTextAreaElement | null>,
  value: string,
  onChange: (value: string) => void,
  maxLength?: number,
) {
  const pendingCaret = useRef<number | null>(null)

  // After the new value renders: React writes the value first, which would
  // otherwise leave the caret at the end.
  useLayoutEffect(() => {
    const caret = pendingCaret.current
    const el = inputRef.current
    if (caret === null || !el) return
    pendingCaret.current = null
    el.focus()
    el.setSelectionRange(caret, caret)
  })

  return useCallback(
    (text: string) => {
      const el = inputRef.current
      const result = insertAtCaret(
        value,
        el?.selectionStart ?? null,
        el?.selectionEnd ?? null,
        text,
        maxLength,
      )
      if (!result) {
        el?.focus()
        return
      }
      pendingCaret.current = result.caret
      onChange(result.value)
    },
    [inputRef, value, onChange, maxLength],
  )
}
