// biome-ignore lint/style/noRestrictedImports: the one wrapper that adds the player's preference to the OS setting
import { type Transition, useReducedMotion } from 'motion/react'
import { MOTION_SCALE, motionMode } from '@/lib/preferences'
import { useSettingsStore } from '@/stores/settingsStore'

/**
 * True when motion should be reduced: the OS asks for it, or the player
 * turned on reduce motion or set animation speed to none. Use it instead of
 * Motion's useReducedMotion, which only reads the OS setting.
 */
export function useReducedMotionPreference(): boolean {
  const os = useReducedMotion() ?? false
  const off = useSettingsStore(s => motionMode(s.settings) === 'none')
  return os || off
}

/** Duration multiplier of the animation speed preference (1, 0.5 or 0). */
export function useMotionScale(): number {
  return useSettingsStore(s => MOTION_SCALE[motionMode(s.settings)])
}

type AnyTransition = Transition & Record<string, unknown>

/**
 * Speeds a Motion transition up by the animation speed multiplier: tween
 * durations and delays scale by it, and springs get stiffer and more damped
 * so they settle in about that fraction of the time with the same bounce
 * (a spring's period goes as 1/sqrt(stiffness)). Per-property transitions
 * nested in the object are scaled too. Scale 1 returns the input unchanged;
 * scale 0 is left to MotionGlobalConfig.skipAnimations.
 */
export function scaleTransition<T extends Transition>(t: T, scale: number): T {
  if (scale === 1 || scale <= 0) return t
  const out: AnyTransition = { ...(t as AnyTransition) }
  for (const [key, value] of Object.entries(out)) {
    if (typeof value === 'number') {
      if (key === 'duration' || key === 'delay' || key === 'repeatDelay') out[key] = value * scale
      else if (key === 'stiffness') out[key] = value / (scale * scale)
      else if (key === 'damping') out[key] = value / scale
    } else if (value && typeof value === 'object' && !Array.isArray(value)) {
      out[key] = scaleTransition(value as Transition, scale)
    }
  }
  return out as T
}
