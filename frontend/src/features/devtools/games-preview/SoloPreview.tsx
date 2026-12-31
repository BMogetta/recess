import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { GameOverPanel } from '@/features/game/components/GameOverPanel'
import { GameTopBar } from '@/features/game/components/GameTopBar'
import { SurrenderModal } from '@/features/game/components/SurrenderModal'
import gameStyles from '@/features/game/Game.module.css'
import { canVotePause, gameStatusText } from '@/features/game/game-status'
import type { TeamResult } from '@/features/game/team-result'
import { testId } from '@/utils/testId'
import { Segmented } from './GamesPreview'
import styles from './SoloPreview.module.css'

export const SOLO_SCENARIOS = ['playing', 'victory', 'defeat', 'completed', 'forfeit'] as const
export type SoloScenario = (typeof SOLO_SCENARIOS)[number]

const SOLO_LABELS: Record<SoloScenario, string> = {
  playing: 'Playing',
  victory: 'Victory',
  defeat: 'Defeat',
  completed: 'Completed',
  forfeit: 'Forfeit',
}

const RESULTS: Partial<Record<SoloScenario, TeamResult>> = {
  victory: { outcome: 'victory', score: 42, max_score: 42 },
  defeat: { outcome: 'defeat', score: 9, max_score: 42 },
  completed: { outcome: 'completed', score: 31, max_score: 42 },
}

const LOCAL_ID = 'p-local'
const PLAYERS = [{ id: LOCAL_ID, username: 'you' }]
// No game offers solo play yet: the top bar names a registered game, the
// board is a stand-in, and the summary uses an id with no game summary (a
// real game's reason and body would expect its own final state).
const GAME_ID = 'rootaccess'
const SUMMARY_GAME_ID = 'solo-preview'

/**
 * The game page chrome of a solo run (top bar, game over summary and
 * actions, surrender confirmation) with mocked data, until a game
 * implements solo play.
 */
export function SoloPreview() {
  const { t } = useTranslation()
  const [scenario, setScenario] = useState<SoloScenario>('playing')
  const team = RESULTS[scenario] ?? null
  const isOver = team !== null
  const statusText = gameStatusText(t, {
    gameId: GAME_ID,
    localPlayerId: LOCAL_ID,
    isSpectator: false,
    isSuspended: false,
    isMyTurn: !isOver,
    isSolo: true,
    gameOver: { winnerId: null, isDraw: false, team },
  })

  return (
    <div className={styles.root} {...testId('preview-solo')}>
      <Segmented
        label='Solo scenario'
        options={SOLO_SCENARIOS}
        value={scenario}
        getLabel={s => SOLO_LABELS[s]}
        onSelect={setScenario}
        idPrefix='preview-solo'
      />
      <div className={`${gameStyles.root} ${styles.stage}`} data-game-page=''>
        <div className={gameStyles.panel}>
          <GameTopBar
            gameId={GAME_ID}
            moveCount={12}
            lastMoveAt=''
            statusText={statusText}
            isOver={isOver}
            isSuspended={false}
            canPause={canVotePause({
              isSolo: true,
              isSpectator: false,
              isOver,
              isSuspended: false,
              votedPause: false,
            })}
            isPausePending={false}
            slotRef={() => {}}
            onLobby={() => setScenario('forfeit')}
            onPause={() => {}}
          />
          <div className={gameStyles.boardWrapper}>
            <div className={styles.board}>Solo game board (no game offers solo play yet)</div>
          </div>
          {team && (
            <GameOverPanel
              key={scenario}
              gameId={SUMMARY_GAME_ID}
              state={null}
              players={PLAYERS}
              localPlayerId={LOCAL_ID}
              isSpectator={false}
              result={{ winnerId: null, isDraw: false, team, solo: true }}
              rating={null}
              revealDelayMs={0}
              actions={{
                isSpectator: false,
                isRanked: false,
                isSolo: true,
                votedRematch: false,
                rematchVotes: 0,
                totalPlayers: 1,
                isRematchPending: false,
                onBackToLobby: () => {},
                onViewReplay: () => {},
                onRematch: () => {},
              }}
            />
          )}
        </div>
      </div>
      {scenario === 'forfeit' && (
        <SurrenderModal
          isSolo={true}
          isPending={false}
          onConfirm={() => setScenario('defeat')}
          onCancel={() => setScenario('playing')}
        />
      )}
    </div>
  )
}
