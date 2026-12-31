import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { testId } from '@/utils/testId'
import styles from '../Game.module.css'

/** Seconds left when the timer turns urgent. */
const URGENT_SECS = 10

interface TurnTimerProps {
  turnTimeoutSecs?: number
  lastMoveAt: string
  isOver: boolean
  isSuspended: boolean
  /** Called when the timer enters its urgent seconds (once per turn). */
  onWarning?: () => void
}

export function TurnTimer({
  turnTimeoutSecs,
  lastMoveAt,
  isOver,
  isSuspended,
  onWarning,
}: TurnTimerProps) {
  const { t } = useTranslation()
  const [remaining, setRemaining] = useState(() => calcRemaining(turnTimeoutSecs ?? 0, lastMoveAt))

  useEffect(() => {
    if (isOver || !turnTimeoutSecs || turnTimeoutSecs <= 0) {
      return
    }

    // While suspended, freeze — don't tick.
    if (isSuspended) {
      return
    }

    // Recalculate from lastMoveAt (backend is source of truth).
    setRemaining(calcRemaining(turnTimeoutSecs, lastMoveAt))

    const interval = setInterval(() => {
      setRemaining(calcRemaining(turnTimeoutSecs, lastMoveAt))
    }, 1000)

    return () => clearInterval(interval)
  }, [turnTimeoutSecs, lastMoveAt, isOver, isSuspended])

  // Fires on the way into the urgent window, so once per turn.
  const running = !isOver && !!turnTimeoutSecs && turnTimeoutSecs > 0 && !isSuspended
  const warning = running && remaining > 0 && remaining <= URGENT_SECS
  const onWarningRef = useRef(onWarning)
  onWarningRef.current = onWarning
  useEffect(() => {
    if (warning) onWarningRef.current?.()
  }, [warning])

  if (isOver || !turnTimeoutSecs || turnTimeoutSecs <= 0) {
    return null
  }

  const secs = Math.max(0, remaining)
  const paused = isSuspended
  const urgent = !paused && secs <= URGENT_SECS

  return (
    <span
      className={`${styles.turnTimer} ${urgent ? styles.turnTimerUrgent : ''} ${paused ? styles.turnTimerPaused : ''}`}
      {...testId('turn-timer')}
    >
      {paused ? t('game.timerPaused', { seconds: secs }) : `${secs}s`}
    </span>
  )
}

function calcRemaining(timeoutSecs: number, lastMoveAt: string): number {
  const deadline = new Date(lastMoveAt).getTime() + timeoutSecs * 1000
  return Math.ceil((deadline - Date.now()) / 1000)
}
