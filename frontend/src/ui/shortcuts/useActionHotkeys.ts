import { type AppHotkey, getHotkeyManager, useHotkeys } from '@tanstack/react-hotkeys'
import { type RefObject, useLayoutEffect } from 'react'
import { isModalOpen } from '@/ui/isModalOpen'

/** One registered action: its app hotkey and what it does now. */
export interface ActionBinding {
  hotkey: AppHotkey
  run: () => void
  /** Whether the action can run now. Disabled keys reach the page as usual. */
  enabled?: boolean
  /** Fire again while the key is held (zoom). Off by default: one press, one action. */
  repeat?: boolean
  /** Fire only for key presses inside this element (the board stage). */
  target?: RefObject<HTMLElement | null>
  /**
   * Keep firing while a modal dialog is open. Only the help toggle sets it,
   * so `?` can close the help it opened.
   */
  ignoreModals?: boolean
}

/**
 * Activates a hotkey scope while the component is mounted. App hotkeys
 * declared with a scope fire only while it is active. Activations are
 * counted, so two hands on screen keep `hand` active until both unmount.
 */
export function useHotkeyScope(scope: string) {
  useLayoutEffect(() => getHotkeyManager().activateScope(scope), [scope])
}

/**
 * Registers actions through TanStack Hotkeys, with the player's current
 * binding of each. The default `ignoreInputs: 'auto'` keeps typing keys in
 * text fields and Enter or Space on a focused button, and no action fires
 * while a modal dialog is open (except an `ignoreModals` one).
 */
export function useActionHotkeys(bindings: readonly ActionBinding[]) {
  useHotkeys(
    bindings.map(b => ({
      hotkey: b.hotkey,
      callback: () => b.run(),
      options: {
        enabled: () => (b.enabled ?? true) && (b.ignoreModals || !isModalOpen()),
        requireReset: !b.repeat,
        // A key the focused control already handled (arrows in a hand, on
        // the board) stays with it, even if the player bound it here too.
        ignoreDefaultPrevented: true,
        // The React adapter reads an explicit undefined target as "wait for
        // the element", so leave it out for document-wide actions.
        ...(b.target ? { target: b.target } : {}),
      },
    })),
  )
}

/** A game's actions: activates the game's scope and registers them. */
export function useGameHotkeys(scope: string, bindings: readonly ActionBinding[]) {
  useHotkeyScope(scope)
  useActionHotkeys(bindings)
}
