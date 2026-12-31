/**
 * Screenshot limits of create_feedback.request.json. The server checks them
 * again and also sniffs the bytes, so these checks only save a round trip.
 */
export const SCREENSHOT_MAX_BYTES = 1024 * 1024
export const SCREENSHOT_TYPES = ['image/png', 'image/jpeg', 'image/webp'] as const
export type ScreenshotType = (typeof SCREENSHOT_TYPES)[number]

export type ScreenshotProblem = 'type' | 'size' | 'empty'

export function isScreenshotType(type: string): type is ScreenshotType {
  return (SCREENSHOT_TYPES as readonly string[]).includes(type)
}

/** Why a picked file cannot be attached, or null when it can. */
export function checkScreenshot(file: { type: string; size: number }): ScreenshotProblem | null {
  if (!isScreenshotType(file.type)) return 'type'
  if (file.size === 0) return 'empty'
  if (file.size > SCREENSHOT_MAX_BYTES) return 'size'
  return null
}

/** Reads a file as plain base64 (no `data:` prefix), as the API expects. */
export function readAsBase64(file: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onerror = () => reject(reader.error ?? new Error('read failed'))
    reader.onload = () => {
      const url = String(reader.result)
      resolve(url.slice(url.indexOf(',') + 1))
    }
    reader.readAsDataURL(file)
  })
}

/**
 * Route template of the current page ("/profile/$playerId"), never the
 * concrete path, so no other player's or room's id is sent.
 */
export function routeTemplate(routeId: string | undefined): string {
  if (!routeId || routeId.length > 200 || !ROUTE_TEMPLATE.test(routeId)) return '/'
  return routeId
}

/** The route pattern of create_feedback.request.json: letters only, `$` for params. */
const ROUTE_TEMPLATE = /^\/([$]?[A-Za-z][A-Za-z._-]*(\/[$]?[A-Za-z][A-Za-z._-]*)*)?$/

/** App version as the API accepts it (`dev` when unknown). */
export function appVersion(raw: string | undefined): string {
  const clean = (raw ?? '')
    .trim()
    .replace(/[^A-Za-z0-9._+-]/g, '-')
    .slice(0, 64)
  return clean || 'dev'
}
