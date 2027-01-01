/**
 * Move payload for marking a cell (0 to 8, row by row), in the shape the
 * engine parses.
 *
 * @package
 */
export function cellPayload(cell: number): Record<string, unknown> {
  return { cell }
}
