import type { Shortcut } from '@/ui/shortcuts'

/**
 * The keys `BoardStage` handles while the board has focus. Keep in step with
 * its `onKeyDown` and wheel handler: the shortcuts overlay lists these for
 * every game that draws its board in a stage.
 */
export const BOARD_STAGE_SHORTCUTS: readonly Shortcut[] = [
  { keys: [['+'], ['=']], action: 'shortcuts.stage.zoomIn' },
  { keys: [['-']], action: 'shortcuts.stage.zoomOut' },
  {
    keys: [
      ['ctrl', 'wheel'],
      ['cmd', 'wheel'],
    ],
    action: 'shortcuts.stage.wheel',
  },
  { keys: [['wheel'], ['shift', 'wheel']], action: 'shortcuts.stage.wheelPan' },
  { keys: [['0']], action: 'shortcuts.stage.fit' },
  { keys: [['arrows']], action: 'shortcuts.stage.pan' },
  { keys: [['shift', 'arrows']], action: 'shortcuts.stage.panFast' },
]
