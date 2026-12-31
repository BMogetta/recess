/**
 * Turn notification system for hidden tabs.
 *
 * Sends a browser Notification when it becomes the player's turn and the tab
 * is not visible. The turn sound is the game's `my_turn` event, which the
 * game socket plays whether the tab is visible or not.
 *
 * Usage:
 *   1. Call `requestPermission()` once on game start.
 *   2. Call `notifyTurn()` when a move_applied event arrives and it's now
 *      the local player's turn.
 *
 * The WakeLock keeps the screen awake during the player's turn to prevent
 * the timer from ticking away while the screen is off (mobile).
 */

// -- Permission ---------------------------------------------------------------

/** Ask for notification permission. No-op if already granted or denied. */
export async function requestPermission(): Promise<NotificationPermission> {
  if (!('Notification' in window)) return 'denied'
  if (Notification.permission !== 'default') return Notification.permission
  return Notification.requestPermission()
}

// -- Turn notification --------------------------------------------------------

/**
 * Show a system notification when the tab is hidden.
 * When the tab is visible, this is a no-op (the UI itself is enough).
 */
export function notifyTurn(): void {
  if (!document.hidden) return

  if ('Notification' in window && Notification.permission === 'granted') {
    new Notification("It's your turn!", {
      body: 'Make your move in Recess',
      icon: '/icon-192.png',
      tag: 'turn-notification',
    })
  }
}

// -- WakeLock -----------------------------------------------------------------

let wakeLock: WakeLockSentinel | null = null

/** Request a screen wake lock. No-op if not supported or already held. */
export async function acquireWakeLock(): Promise<void> {
  if (wakeLock) return
  if (!('wakeLock' in navigator)) return
  try {
    wakeLock = await navigator.wakeLock.request('screen')
    wakeLock.addEventListener('release', () => {
      wakeLock = null
    })
  } catch {
    // WakeLock can fail if the tab is not visible — safe to ignore.
  }
}

/** Release the screen wake lock. */
export async function releaseWakeLock(): Promise<void> {
  if (!wakeLock) return
  await wakeLock.release()
  wakeLock = null
}
