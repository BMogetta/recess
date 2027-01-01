import '@testing-library/jest-dom/vitest'
import { i18n } from '@/lib/i18n'
import { loadAvatarRenderer } from '@/ui/avatar/useAvatarUri'

// Spanish loads on demand in the app; tests read it synchronously
// (getFixedT('es')), so load it up front.
await i18n.loadLanguages('es')

// Avatars render once the lazy DiceBear chunk is in; tests assert the
// rendered image right away, so load it up front.
await loadAvatarRenderer()

// Node 22+ ships its own experimental `localStorage` global. Without
// --localstorage-file it is an inert accessor that yields undefined, and it
// shadows jsdom's implementation. Install a spec-shaped in-memory Storage so
// tests (and code under test) get a working, per-run store.
class MemoryStorage implements Storage {
  private items = new Map<string, string>()

  get length(): number {
    return this.items.size
  }

  clear(): void {
    this.items.clear()
  }

  getItem(key: string): string | null {
    return this.items.get(String(key)) ?? null
  }

  key(index: number): string | null {
    return Array.from(this.items.keys())[index] ?? null
  }

  removeItem(key: string): void {
    this.items.delete(String(key))
  }

  setItem(key: string, value: string): void {
    this.items.set(String(key), String(value))
  }
}

function storageWorks(name: 'localStorage' | 'sessionStorage'): boolean {
  try {
    const s = globalThis[name]
    if (!s) return false
    s.setItem('__probe__', '1')
    s.removeItem('__probe__')
    return true
  } catch {
    return false
  }
}

for (const name of ['localStorage', 'sessionStorage'] as const) {
  if (storageWorks(name)) continue
  const storage = new MemoryStorage()
  Object.defineProperty(globalThis, name, { value: storage, configurable: true, writable: true })
  if (typeof window !== 'undefined' && window !== globalThis) {
    Object.defineProperty(window, name, { value: storage, configurable: true, writable: true })
  }
}
