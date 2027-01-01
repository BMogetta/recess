import { useSyncExternalStore } from 'react'
import type { AvatarSpec } from './avatarSpec'

type Renderer = typeof import('./renderAvatar')
type RenderAvatar = Renderer['avatarDataUri']

// DiceBear and the Lorelei style are about 46 KB gzip: they load in their own
// chunk the first time an avatar mounts instead of with the entry bundle.
// Until then an avatar shows its empty circle (the Avatar background).
let render: RenderAvatar | null = null
let loading: Promise<RenderAvatar> | null = null
const listeners = new Set<() => void>()

// Avatars already on screen do not remount after a failed load, so retry a
// few times with backoff while any is mounted.
const MAX_RETRIES = 3
let retries = 0

function scheduleRetry() {
  if (retries >= MAX_RETRIES) return
  const delay = 2000 * 2 ** retries
  retries++
  setTimeout(() => {
    if (!render && listeners.size > 0) loadAvatarRenderer().catch(() => {})
  }, delay)
}

/**
 * Loads the avatar renderer once and resolves with it. A failed load is
 * forgotten, so the next avatar that mounts (or a scheduled retry) tries
 * again.
 */
export function loadAvatarRenderer(): Promise<RenderAvatar> {
  loading ??= import('./renderAvatar').then(
    module => {
      render = module.avatarDataUri
      for (const listener of listeners) listener()
      return render
    },
    (err: unknown) => {
      loading = null
      scheduleRetry()
      throw err
    },
  )
  return loading
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener)
  if (!render) {
    // A failed chunk load leaves the placeholder; nothing else to report.
    loadAvatarRenderer().catch(() => {})
  }
  return () => {
    listeners.delete(listener)
  }
}

function getRenderer(): RenderAvatar | null {
  return render
}

/**
 * The avatar renderer (spec to SVG data URI), or null while it loads. For
 * components that render several specs; `useAvatarUri` covers one.
 */
export function useAvatarRenderer(): RenderAvatar | null {
  return useSyncExternalStore(subscribe, getRenderer, getRenderer)
}

/**
 * SVG data URI of a spec, or undefined while the renderer loads.
 */
export function useAvatarUri(spec: AvatarSpec): string | undefined {
  return useAvatarRenderer()?.(spec)
}
