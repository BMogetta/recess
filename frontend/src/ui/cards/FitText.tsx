import { type HTMLAttributes, type ReactNode, useLayoutEffect, useRef } from 'react'
import styles from './FitText.module.css'
import {
  FIT_MIN_PX,
  fitsBox,
  isUnmeasured,
  minScaleFor,
  rectInside,
  searchFitScale,
} from './fitMath'

export interface FitTextProps extends Omit<HTMLAttributes<HTMLElement>, 'children'> {
  children: ReactNode
  /** Element for the box. Defaults to a span, so it is valid inside buttons. */
  as?: 'span' | 'div' | 'p'
  /** Floor for the shrunk font size, in CSS pixels. */
  minPx?: number
}

/**
 * A text block that always shows its text in full. The box gets its size
 * and its largest font size from the caller's class; when the text would
 * overflow the box on any side, FitText steps the font size down (binary
 * search, see fitMath) until it fits, and back up when there is room again.
 * Words break only at real break points (spaces, <wbr>, hyphens), so a word
 * wider than the box shrinks the text instead of splitting.
 *
 * The box must have a definite width, and a definite height to fit
 * vertically (an auto-height box only constrains width). It refits when the
 * box or its parent resizes, when the text's own size changes outside a fit
 * (a font scale change), when the text changes and when web fonts load.
 * `data-fit` on the box reads `fit`, or `overflow` when even `minPx` does
 * not fit.
 */
export function FitText({
  children,
  as: Tag = 'span',
  minPx = FIT_MIN_PX,
  className,
  ...rest
}: FitTextProps) {
  const boxRef = useRef<HTMLElement>(null)
  const textRef = useRef<HTMLSpanElement>(null)
  const refitRef = useRef<(() => void) | null>(null)
  const fittedText = useRef<string | null>(null)

  useLayoutEffect(() => {
    const box = boxRef.current
    const text = textRef.current
    if (!box || !text) return
    let frame = 0
    // Sizes after the last fit: observer callbacks for the size a fit just
    // produced must not start another fit.
    let last = { boxW: -1, boxH: -1, textW: -1, textH: -1 }

    const measure = () => {
      if (!fitsBox(box, { left: text.offsetLeft, top: text.offsetTop })) return false
      // The text block against the box at sub-pixel precision, which
      // whole-pixel scroll sizes round away (vertical: the sides are covered
      // by the scroll width and the offset).
      const inner = text.getBoundingClientRect()
      const outer = box.getBoundingClientRect()
      return rectInside(
        { left: outer.left, right: outer.right, top: inner.top, bottom: inner.bottom },
        outer,
      )
    }
    const refit = () => {
      frame = 0
      fittedText.current = text.textContent
      if (isUnmeasured(box)) return
      const apply = (scale: number) => text.style.setProperty('--fit-scale', String(scale))
      apply(1)
      const basePx = Number.parseFloat(getComputedStyle(box).fontSize)
      const scale = searchFitScale(
        s => {
          apply(s)
          return measure()
        },
        minScaleFor(basePx, minPx),
      )
      apply(scale)
      box.dataset.fit = measure() ? 'fit' : 'overflow'
      last = {
        boxW: box.clientWidth,
        boxH: box.clientHeight,
        textW: text.offsetWidth,
        textH: text.offsetHeight,
      }
    }
    const schedule = () => {
      if (!frame) frame = requestAnimationFrame(refit)
    }
    refitRef.current = refit

    refit()
    const observer =
      typeof ResizeObserver === 'undefined'
        ? null
        : new ResizeObserver(() => {
            const changed =
              box.clientWidth !== last.boxW ||
              box.clientHeight !== last.boxH ||
              text.offsetWidth !== last.textW ||
              text.offsetHeight !== last.textH
            if (changed) schedule()
          })
    observer?.observe(box)
    observer?.observe(text)
    // A content-sized box only grows back when its parent has room again.
    if (box.parentElement) observer?.observe(box.parentElement)
    const fonts = typeof document !== 'undefined' ? document.fonts : undefined
    fonts?.addEventListener?.('loadingdone', schedule)
    return () => {
      refitRef.current = null
      observer?.disconnect()
      fonts?.removeEventListener?.('loadingdone', schedule)
      if (frame) cancelAnimationFrame(frame)
    }
  }, [minPx])

  // Children are often new JSX on every render: refit only when the text
  // itself changed, not on every parent render.
  useLayoutEffect(() => {
    if (textRef.current && textRef.current.textContent !== fittedText.current) {
      refitRef.current?.()
    }
  })

  return (
    <Tag
      ref={boxRef as never}
      className={className ? `${styles.box} ${className}` : styles.box}
      data-fit-text=''
      {...rest}
    >
      <span ref={textRef} className={styles.text}>
        {children}
      </span>
    </Tag>
  )
}
