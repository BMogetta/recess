import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useReducedMotionPreference } from '@/hooks/useMotionPreference'
import type { Gif } from '@/lib/schema-generated.zod'
import { testId } from '@/utils/testId'
import styles from './GifImage.module.css'

interface Props {
  gif: Gif
  /**
   * Animate regardless of reduce motion, for a parent that tracks hover
   * and focus itself (the picker's result buttons).
   */
  playing?: boolean
  /**
   * In a message: the GIF is a play/pause toggle (WCAG 2.2.2, a looping
   * animation needs a way to stop it). It starts playing, or still under
   * reduce motion, where hover and focus also play it. In the picker the
   * result is already a button, so the image is never interactive itself.
   */
  interactive?: boolean
  testId?: string
}

/**
 * A GIPHY GIF loaded from GIPHY's CDN (never rehosted). Under reduce
 * motion it shows the still frame until hovered, focused or tapped. The
 * browser sends GIPHY no referrer.
 */
export function GifImage({ gif, playing, interactive = false, testId: tid }: Props) {
  const { t } = useTranslation()
  const reduce = useReducedMotionPreference()
  const [hovered, setHovered] = useState(false)
  // null = the player has not toggled it: follow the motion preference.
  const [chosen, setChosen] = useState<boolean | null>(null)
  const on = chosen ?? !reduce
  const animate = interactive
    ? on || (reduce && chosen === null && hovered)
    : !reduce || playing === true
  const title = gif.title || t('gif.untitled')
  const img = (
    <img
      className={styles.img}
      src={animate ? gif.url : gif.still_url}
      alt={title}
      width={gif.width}
      height={gif.height}
      loading='lazy'
      decoding='async'
      referrerPolicy='no-referrer'
      draggable={false}
      {...testId(tid ?? `gif-${gif.id}`)}
      data-playing={animate || undefined}
    />
  )
  if (!interactive) return img
  return (
    <button
      type='button'
      className={styles.toggle}
      aria-pressed={on}
      aria-label={t(on ? 'gif.pause' : 'gif.play', { title })}
      onClick={() => setChosen(!on)}
      onPointerEnter={() => setHovered(true)}
      onPointerLeave={() => setHovered(false)}
      onFocus={() => setHovered(true)}
      onBlur={() => setHovered(false)}
    >
      {img}
    </button>
  )
}
