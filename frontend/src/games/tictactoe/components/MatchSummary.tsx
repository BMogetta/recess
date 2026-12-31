import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import styles from './MatchSummary.module.css'
import { LINES, type TicTacToeState, winningLine } from './TicTacToe'

const LINE_KEYS = [
  'ttt.summary.line.rowTop',
  'ttt.summary.line.rowMiddle',
  'ttt.summary.line.rowBottom',
  'ttt.summary.line.colLeft',
  'ttt.summary.line.colCenter',
  'ttt.summary.line.colRight',
  'ttt.summary.line.diagDown',
  'ttt.summary.line.diagUp',
] as const

/** Name of the completed line ("the left column"), or null. */
function lineName(board: string[], t: TFunction): string | null {
  const line = winningLine(board)
  if (!line) return null
  const i = LINES.findIndex(l => l.every((c, k) => c === line[k]))
  return t(LINE_KEYS[i])
}

function reason(
  state: TicTacToeState,
  _result: SummaryResult,
  _name: (id: string) => string,
  t: TFunction,
) {
  const line = lineName(state.board, t)
  if (line) return t('ttt.summary.reasonLine', { line })
  if (state.board.every(c => c !== '')) return t('ttt.summary.reasonFull')
  return null
}

/** Final board with the winning line marked by a heavier frame and in words. */
function Body({ state }: SummaryBodyProps<TicTacToeState>) {
  const { t } = useTranslation()
  const line: readonly number[] | null = winningLine(state.board)
  const name = lineName(state.board, t)
  const mark = line ? state.board[line[0]] : ''
  const cells = state.board.map((m, i) =>
    m ? t('ttt.cellMark', { n: i + 1, mark: m }) : t('ttt.cell', { n: i + 1 }),
  )
  return (
    <div className={styles.root}>
      <div
        className={styles.board}
        role='img'
        aria-label={t('ttt.summary.board', { cells: cells.join(', ') })}
        {...testId('ttt-summary-board')}
      >
        {state.board.map((m, i) => (
          <span
            // biome-ignore lint/suspicious/noArrayIndexKey: cells are positional
            key={i}
            className={styles.cell}
            data-win={line?.includes(i) || undefined}
            aria-hidden='true'
          >
            {m}
          </span>
        ))}
      </div>
      {name && (
        <p className={styles.line} {...testId('ttt-summary-line')}>
          {t('ttt.summary.winningLine', { line: name, mark })}
        </p>
      )}
    </div>
  )
}

/** @package */
export const ticTacToeSummary: GameMatchSummary<TicTacToeState> = { reason, Body }
