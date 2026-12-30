import type { CSSProperties, ReactNode } from 'react'
import type { PaperKind } from './cardData'
import styles from './PaperSheet.module.css'

/** Ragged bottom edge as a clip-path polygon, fixed so every slip tears the
 * same way (a seeded walk, not Math.random). */
function tornClip(): string {
  let seed = 7
  const rand = () => {
    seed = (seed * 16_807) % 2_147_483_647
    return seed / 2_147_483_647
  }
  const steps = 16
  const pts = ['0 0', '100% 0']
  for (let i = steps; i >= 0; i--) {
    pts.push(`${((100 * i) / steps).toFixed(2)}% calc(100% - ${(rand() * 3.5).toFixed(2)}cqw)`)
  }
  return `polygon(${pts.join(', ')})`
}

const TORN = tornClip()

interface Props {
  paper: PaperKind
  /** Tears the bottom edge (slips torn off a pad). */
  torn?: boolean
  children: ReactNode
}

/**
 * Worn kraft slip filling the card: a coffee stain, a vignette and a paper
 * ruling per kind (ruled, graph, hatched), so the paper itself tells the
 * sale rule apart without colour. Children lie on it in card units.
 * @package
 */
export function PaperSheet({ paper, torn = false, children }: Props) {
  return (
    <span
      className={styles.sheet}
      data-paper={paper}
      style={torn ? ({ clipPath: TORN } as CSSProperties) : undefined}
    >
      {children}
    </span>
  )
}
