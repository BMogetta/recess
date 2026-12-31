import type { TFunction } from 'i18next'
import type { ForgedProvenanceState } from './types'

/** One line on how the game ended, for the status bar and the summary. @package */
export function endLine(
  t: TFunction,
  state: ForgedProvenanceState,
  name: (id: string) => string,
): string {
  switch (state.end_reason) {
    case 'seals':
      return t('forgedprovenance.end.seals', { name: name(state.winner_id) })
    case 'last_player':
      return t('forgedprovenance.end.last_player', { name: name(state.winner_id) })
    default:
      return t('forgedprovenance.end.over')
  }
}
