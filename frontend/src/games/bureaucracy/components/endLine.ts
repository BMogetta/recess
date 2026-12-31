import type { TFunction } from 'i18next'
import type { BureaucracyState } from './types'

/** One line on how the game ended, for the status bar and the summary. @package */
export function endLine(
  t: TFunction,
  state: BureaucracyState,
  name: (id: string) => string,
  typeName: (type: string) => string,
): string {
  switch (state.end_reason) {
    case 'sanction':
      return t('bureaucracy.end.sanction', {
        name: name(state.loser_id),
        type: typeName(state.sanction_type),
      })
    case 'empty_hand':
      return t('bureaucracy.end.empty_hand', { name: name(state.loser_id) })
    case 'last_player':
      return t('bureaucracy.end.last_player', { name: name(state.winner_id) })
    default:
      return t('bureaucracy.end.over')
  }
}
