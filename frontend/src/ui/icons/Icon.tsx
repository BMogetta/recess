import styles from './Icon.module.css'
import { ICONS } from './icons'

export type IconName = keyof typeof ICONS

/** Fixed sizes, each mapped to a `--size-icon-*` token in global.css. */
export type IconSize = 'xs' | 'sm' | 'md' | 'lg' | 'xl'

export interface IconProps {
  name: IconName
  /** Defaults to `md` (16px). */
  size?: IconSize
  /**
   * Accessible name, only for an icon that carries meaning on its own (no
   * visible text and no labelled control around it). Without it the icon is
   * decorative and hidden from assistive technology, which is right inside a
   * button that already has an `aria-label` or visible text.
   */
  label?: string
  className?: string
}

/**
 * A UI icon from the shared set. It draws in `currentColor`, so it takes the
 * text colour of its parent (and therefore the theme and accent).
 */
export function Icon({ name, size = 'md', label, className }: IconProps) {
  const Glyph = ICONS[name]
  const a11y = label ? { role: 'img', 'aria-label': label } : { 'aria-hidden': true as const }
  return (
    <Glyph
      className={className ? `${styles.icon} ${className}` : styles.icon}
      data-size={size}
      focusable='false'
      {...a11y}
    />
  )
}
