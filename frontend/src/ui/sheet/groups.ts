import type { CellState, FreeformCell, FreeformGroup } from './types'

const DONE: CellState[] = ['marked', 'crossed', 'bonus']

/**
 * A group is complete when every member cell is filled. Shared cells count
 * for every group they belong to.
 */
export function groupComplete(
  groupId: string,
  cells: Pick<FreeformCell, 'groups' | 'state'>[],
): boolean {
  const members = cells.filter(c => c.groups?.includes(groupId))
  return members.length > 0 && members.every(c => DONE.includes(c.state))
}

/** Groups that became complete between two snapshots of the same sheet. */
export function newlyCompleted(
  groups: Pick<FreeformGroup, 'id'>[],
  before: Pick<FreeformCell, 'groups' | 'state'>[],
  after: Pick<FreeformCell, 'groups' | 'state'>[],
): string[] {
  return groups
    .filter(g => !groupComplete(g.id, before) && groupComplete(g.id, after))
    .map(g => g.id)
}
