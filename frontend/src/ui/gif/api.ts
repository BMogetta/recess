import { ApiError, validatedRequest } from '@/lib/api'
import { getGifConfigResponseSchema, searchGifsResponseSchema } from '@/lib/schema-generated.zod'

/** GIF search through chat-service (GIPHY behind our backend). */
export const gifs = {
  config: () => validatedRequest(getGifConfigResponseSchema, '/dm/gifs/config'),
  /** Trending GIFs when `q` is empty. */
  search: (q: string, offset: number, lang: string) => {
    const params = new URLSearchParams({ q, offset: String(offset), lang })
    return validatedRequest(searchGifsResponseSchema, `/dm/gifs?${params}`)
  },
}

/** Query key of the GIF config; the picker invalidates it when the server says GIFs are off. */
export const gifConfigKey = ['gifs', 'config'] as const

export type GifSearchFailure = 'busy' | 'off' | 'error'

/**
 * Sorts a failed search into what the picker tells the player: busy (the
 * app-wide or player budget is spent, or GIPHY failed), off (no key or the
 * flag is off), or a generic error.
 */
export function gifSearchFailure(err: unknown): GifSearchFailure {
  if (!(err instanceof ApiError)) return 'error'
  if (err.status === 429) return 'busy'
  if (err.status === 503) return err.message === 'gif_search_unavailable' ? 'busy' : 'off'
  return 'error'
}
