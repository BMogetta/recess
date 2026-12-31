import { defineAppHotkeys } from '@tanstack/react-hotkeys'
import { type Shortcut, STAGE_SCOPE } from '@/ui/shortcuts'

/**
 * The zoom keys of `BoardStage`, rebindable and shared by every game that
 * draws its board in a stage. They fire while the board or a piece on it
 * has focus.
 */
export const STAGE_HOTKEYS = defineAppHotkeys({
  'stage.zoomIn': {
    hotkey: { default: '+', alternates: ['='] },
    scope: STAGE_SCOPE,
    meta: { name: 'shortcuts.stage.zoomIn' },
  },
  'stage.zoomOut': {
    hotkey: { default: '-', alternates: ['_'] },
    scope: STAGE_SCOPE,
    meta: { name: 'shortcuts.stage.zoomOut' },
  },
  'stage.fit': { hotkey: '0', scope: STAGE_SCOPE, meta: { name: 'shortcuts.stage.fit' } },
})

/**
 * The stage keys that cannot be rebound: the wheel and the arrow keys that
 * pan. Keep in step with `BoardStage`'s `onKeyDown` and wheel handler.
 */
export const BOARD_STAGE_SHORTCUTS: readonly Shortcut[] = [
  {
    keys: [
      ['ctrl', 'wheel'],
      ['cmd', 'wheel'],
    ],
    action: 'shortcuts.stage.wheel',
  },
  { keys: [['wheel'], ['shift', 'wheel']], action: 'shortcuts.stage.wheelPan' },
  { keys: [['arrows']], action: 'shortcuts.stage.pan' },
  { keys: [['shift', 'arrows']], action: 'shortcuts.stage.panFast' },
]
