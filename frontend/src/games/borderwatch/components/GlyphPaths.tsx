import styles from './GlyphPaths.module.css'
import type { Glyph } from './heraldry'

/**
 * SVG paths of a heraldry glyph. The primitive that draws it sets the ink,
 * halo and stroke widths through --glyph-* custom properties.
 * @package
 */
export function GlyphPaths({ glyph }: { glyph: Glyph }) {
  const transforms = glyph.repeat ?? [undefined]
  return (
    <>
      {transforms.map(transform => (
        <g key={transform ?? 'base'} transform={transform}>
          {glyph.line && <path className={styles.halo} d={glyph.line} />}
          {glyph.fill && <path className={styles.fill} d={glyph.fill} />}
          {glyph.line && <path className={styles.line} d={glyph.line} />}
        </g>
      ))}
    </>
  )
}
