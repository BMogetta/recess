// Window state is a per-device convenience kept in localStorage. Storage
// can be missing or full (private mode), so every access is guarded and the
// state then lasts for the page's lifetime only.

/** The stored JSON value under `key` read with `parse`, or null. */
export function loadStored<T>(key: string, parse: (value: unknown) => T | null): T | null {
  try {
    const raw = localStorage.getItem(key)
    return raw === null ? null : parse(JSON.parse(raw))
  } catch {
    // Unavailable, or not valid JSON: treated as nothing stored.
    return null
  }
}

/** Keeps `value` as JSON under `key`; does nothing without storage. */
export function saveStored(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value))
  } catch {
    // Storage unavailable or full: the state lasts until the page unloads.
  }
}
