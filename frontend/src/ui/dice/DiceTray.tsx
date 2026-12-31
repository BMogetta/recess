import { useEffect, useRef, useState } from 'react'
import { playCue, type SoundCue } from '@/lib/sfx'
import { testId } from '@/utils/testId'
import { Coin } from './Coin'
import styles from './Dice.module.css'
import { Die } from './Die'
import type { DiceTrayProps, TrayItem } from './types'

function describe(items: TrayItem[]): string {
  return items
    .map(item =>
      item.kind === 'coin' ? `coin ${item.result ?? ''}` : `d${item.sides} ${item.value ?? ''}`,
    )
    .join(', ')
}

/** One die rattles alone; several clatter together. Coins have no sound yet. */
function throwSound(items: TrayItem[]): SoundCue {
  const dice = items.filter(item => item.kind !== 'coin').length
  if (dice === 0) return null
  return dice === 1 ? 'die.throw' : 'dice.throw'
}

/**
 * Rolls several dice and coins together, each leaving the hand a moment after
 * the previous one, and announces the combined result once all have settled.
 */
export function DiceTray({
  items,
  rollKey,
  staggerMs = 120,
  size = 'md',
  onSettled,
  label = 'Dice tray',
  sound = true,
}: DiceTrayProps) {
  // Small trays sit in tight bars: a short toss keeps dice inside them.
  const tossScale = size === 'sm' ? 0.3 : 1
  const [settled, setSettled] = useState<Set<string>>(new Set())
  const [announcement, setAnnouncement] = useState('')
  const firstKey = useRef(rollKey)
  const onSettledRef = useRef(onSettled)
  onSettledRef.current = onSettled

  useEffect(() => {
    if (rollKey === firstKey.current) return
    firstKey.current = rollKey
    setSettled(new Set())
    setAnnouncement('')
    if (sound) playCue(throwSound(itemsRef.current))
  }, [rollKey, sound])

  function markSettled(id: string) {
    setSettled(prev => (prev.has(id) ? prev : new Set(prev).add(id)))
  }

  // Announce once, when the last die of this roll has settled.
  const allSettled = items.length > 0 && settled.size === items.length
  const itemsRef = useRef(items)
  itemsRef.current = items
  useEffect(() => {
    if (!allSettled) return
    setAnnouncement(`Rolled ${describe(itemsRef.current)}`)
    onSettledRef.current?.(itemsRef.current)
  }, [allSettled])

  return (
    // biome-ignore lint/a11y/useSemanticElements: fieldset adds form chrome to a play area
    <div className={styles.tray} role='group' aria-label={label} {...testId('dice-tray')}>
      {items.map((item, i) =>
        item.kind === 'coin' ? (
          <Coin
            key={item.id}
            result={item.result}
            rollKey={rollKey}
            size={size}
            announce={false}
            delayMs={i * staggerMs}
            tossScale={tossScale}
            onSettled={() => markSettled(item.id)}
          />
        ) : (
          <Die
            key={item.id}
            sides={item.sides}
            value={item.value}
            rollKey={rollKey}
            size={size}
            announce={false}
            delayMs={i * staggerMs}
            tossScale={tossScale}
            onSettled={() => markSettled(item.id)}
          />
        ),
      )}
      <span className={styles.srOnly} aria-live='polite'>
        {announcement}
      </span>
    </div>
  )
}
