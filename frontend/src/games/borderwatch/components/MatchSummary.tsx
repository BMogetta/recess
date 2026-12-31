import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import type { GameMatchSummary, SummaryBodyProps, SummaryResult } from '@/ui/summary'
import { testId } from '@/utils/testId'
import styles from './MatchSummary.module.css'
import type { BorderwatchState } from './types'

/** Glyph per seat, so post ownership never rests on colour alone. */
const SEAT_GLYPHS = ['▲', '■'] as const

/** Index of the first of three adjacent posts held by `owner`, or -1. */
function adjacentRun(state: BorderwatchState, owner: string): number {
  const posts = state.posts
  for (let i = 0; i + 2 < posts.length; i++) {
    if (posts[i].owner === owner && posts[i + 1].owner === owner && posts[i + 2].owner === owner) {
      return i
    }
  }
  return -1
}

function postsHeld(state: BorderwatchState, id: string): number {
  return state.posts.filter(p => p.owner === id).length
}

function reason(
  state: BorderwatchState,
  _result: SummaryResult,
  name: (id: string) => string,
  t: TFunction,
) {
  const winner = state.winner_id
  switch (state.win_reason) {
    case 'line': {
      const start = winner ? adjacentRun(state, winner) : -1
      return start >= 0
        ? t('borderwatch.summary.reason.lineAt', { from: start + 1, to: start + 3 })
        : t('borderwatch.summary.reason.line')
    }
    case 'majority':
      return t('borderwatch.summary.reason.majority')
    case 'stalemate':
      return winner
        ? t('borderwatch.summary.reason.stalemateWin')
        : t('borderwatch.summary.reason.stalemateDraw')
    case 'forfeit': {
      const loser = state.players.find(p => p !== winner) ?? ''
      return t('borderwatch.summary.reason.forfeit', { name: name(loser) })
    }
  }
  return null
}

/** The nine posts as they ended, the winning run framed, and posts per player. */
function Body({ state, result, getUsername }: SummaryBodyProps<BorderwatchState>) {
  const { t } = useTranslation()
  // A surrender ends the session without the game state naming a winner.
  const winner = state.winner_id || result.winnerId
  const runStart = state.win_reason === 'line' && winner ? adjacentRun(state, winner) : -1
  const seat = (id: string) => state.players.indexOf(id)

  return (
    <div className={styles.root}>
      <ol
        className={styles.posts}
        aria-label={t('borderwatch.summary.finalPosts')}
        {...testId('bw-summary-posts')}
      >
        {state.posts.map((post, i) => {
          const owner = post.owner
          const s = owner ? seat(owner) : -1
          const inRun = runStart >= 0 && i >= runStart && i < runStart + 3
          return (
            <li
              // biome-ignore lint/suspicious/noArrayIndexKey: the nine posts are positional
              key={i}
              className={styles.post}
              data-seat={s >= 0 ? s : undefined}
              data-winner={(owner !== '' && owner === winner) || undefined}
              data-run={inRun || undefined}
            >
              <span className={styles.postNumber} aria-hidden='true'>
                {i + 1}
              </span>
              <span className={styles.glyph} aria-hidden='true'>
                {s >= 0 ? SEAT_GLYPHS[s] : '·'}
              </span>
              <span className={styles.srOnly}>
                {owner
                  ? t('borderwatch.summary.postHeld', { n: i + 1, name: getUsername(owner) })
                  : t('borderwatch.summary.postContested', { n: i + 1 })}
              </span>
            </li>
          )
        })}
      </ol>
      <ul className={styles.legend} {...testId('bw-summary-counts')}>
        {state.players.map((id, i) => (
          <li key={id} data-winner={id === winner || undefined}>
            <span aria-hidden='true'>{SEAT_GLYPHS[i]} </span>
            {t('borderwatch.summary.postsHeld', {
              name: getUsername(id),
              count: postsHeld(state, id),
            })}
          </li>
        ))}
      </ul>
    </div>
  )
}

/** @package */
export const borderwatchSummary: GameMatchSummary<BorderwatchState> = { reason, Body }
