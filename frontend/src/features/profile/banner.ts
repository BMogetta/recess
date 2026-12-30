import type { BannerColor } from '@/lib/schema-generated.zod'
import { bannerColorSchema } from '@/lib/schema-generated.zod'

export const BANNER_COLORS = bannerColorSchema.options

/**
 * Theme token behind each banner colour. A fixed table (not string
 * building) so only known tokens reach a style attribute, and the banner
 * follows the active theme.
 */
const BANNER_TOKENS: Record<BannerColor, string> = {
  interactive: 'var(--color-interactive)',
  'interactive-dim': 'var(--color-interactive-dim)',
  success: 'var(--color-success)',
  danger: 'var(--color-danger)',
  warning: 'var(--color-warning)',
  'card-back': 'var(--color-card-back)',
  'sheet-tint-blue': 'var(--color-sheet-tint-blue)',
  'sheet-tint-green': 'var(--color-sheet-tint-green)',
}

export function bannerToken(color: BannerColor | null | undefined): string | undefined {
  return color ? BANNER_TOKENS[color] : undefined
}
