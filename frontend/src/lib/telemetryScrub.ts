// Scrubbing for what the browser sends to the telemetry collector. Console
// arguments, error messages and request paths can carry ids, emails, tokens
// and whole API bodies; only their shape is useful in logs and span names.

/** Longest single value kept as is; longer ones are cut. */
export const MAX_VALUE_LENGTH = 200

/** Longest log body or attribute sent; longer ones are cut. */
export const MAX_BODY_LENGTH = 1000

/** Longest stack trace sent. */
export const MAX_STACK_LENGTH = 4000

const UUID = /\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b/gi
const EMAIL = /[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/g
// An unbroken run this long is a token, a hash or an encoded blob, never a
// word worth reading.
const LONG_TOKEN = /[A-Za-z0-9_\-+/=.]{32,}/g

const UUID_EXACT = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const EMAIL_EXACT = /^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$/
const NUMBER_EXACT = /^\d+$/

/** Cuts text longer than max, marking the cut. */
export function truncate(text: string, max: number): string {
  return text.length > max ? `${text.slice(0, max)}…[truncated]` : text
}

/** Replaces UUIDs, emails and long tokens in text with placeholders. */
export function scrubText(text: string): string {
  return text.replace(UUID, '<uuid>').replace(EMAIL, '<email>').replace(LONG_TOKEN, '<redacted>')
}

function describe(arg: unknown): string {
  if (arg instanceof Error) return `${arg.name}: ${arg.message}`
  if (typeof arg === 'string') return arg
  if (arg === null || arg === undefined || typeof arg !== 'object') return String(arg)
  // Objects (API bodies, state) are never serialized: their keys and values
  // are exactly what must not leave the browser.
  const name = (arg as object).constructor?.name
  return Array.isArray(arg) ? `[array(${arg.length})]` : `[${name || 'object'}]`
}

/**
 * The log body for console arguments: each one described (objects only by
 * their type), scrubbed and cut to MAX_VALUE_LENGTH, the whole cut to
 * MAX_BODY_LENGTH.
 */
export function consoleBody(args: readonly unknown[]): string {
  const parts = args.map(arg => truncate(scrubText(describe(arg)), MAX_VALUE_LENGTH))
  return truncate(parts.join(' '), MAX_BODY_LENGTH)
}

/** Scrubs and cuts every attribute value; stacks keep a longer limit. */
export function scrubAttributes(attrs: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(attrs)) {
    const max = key.endsWith('.stack') ? MAX_STACK_LENGTH : MAX_BODY_LENGTH
    out[key] = truncate(scrubText(value), max)
  }
  return out
}

function templateSegment(segment: string): string {
  let value: string
  try {
    value = decodeURIComponent(segment)
  } catch {
    return '{value}'
  }
  if (UUID_EXACT.test(value)) return '{id}'
  if (NUMBER_EXACT.test(value)) return '{n}'
  if (EMAIL_EXACT.test(value)) return '{email}'
  if (value.length > 32) return '{value}'
  return segment
}

/**
 * The route template of a request path: the query string dropped and every
 * id-like segment (UUID, number, email, long value) replaced by a
 * placeholder, so `/rooms/<uuid>/leave?x=1` becomes `/rooms/{id}/leave`.
 * Span names built from it stay few and carry no ids.
 */
export function pathTemplate(path: string): string {
  const bare = path.split(/[?#]/, 1)[0]
  return bare.split('/').map(templateSegment).join('/')
}
