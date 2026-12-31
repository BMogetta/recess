import type { ReactNode } from 'react'
import styles from './SupplyToken.module.css'

/**
 * Facility supplies on the table. A scan token is a scanner lens, charged or
 * spent; a fault slot is a cartridge fuse, intact or blown. Each pair differs
 * by outline and drawing, not only by colour.
 * @package
 */
export type SupplyTokenKind = 'scan-charged' | 'scan-spent' | 'fuse-intact' | 'fuse-blown'

// Drawn on a 24px grid, one stroke style per kind (see the module CSS).
const DRAWINGS: Record<SupplyTokenKind, ReactNode> = {
  'scan-charged': (
    <>
      <circle className={styles.body} cx='12' cy='12' r='9.5' />
      <circle className={styles.ring} cx='12' cy='12' r='5.5' />
      <path className={styles.sweep} d='M12 12L12 2.5A9.5 9.5 0 0 1 20.2 7.2Z' />
      <circle className={styles.core} cx='12' cy='12' r='1.6' />
      <circle className={styles.core} cx='15.6' cy='6.4' r='1' />
    </>
  ),
  'scan-spent': (
    <>
      <circle className={styles.body} cx='12' cy='12' r='9.5' />
      <circle className={styles.ring} cx='12' cy='12' r='1.6' />
    </>
  ),
  'fuse-intact': (
    <>
      <rect className={styles.body} x='5' y='6.5' width='14' height='11' rx='2' />
      <path className={styles.cap} d='M2.5 9v6M21.5 9v6M2.5 12H5M19 12h2.5' />
      <path className={styles.wire} d='M5 12h14' />
    </>
  ),
  'fuse-blown': (
    <>
      <rect className={styles.body} x='5' y='6.5' width='14' height='11' rx='2' />
      <path className={styles.cap} d='M2.5 9v6M21.5 9v6M2.5 12H5M19 12h2.5' />
      <path className={styles.wire} d='M5 12h4.5l1-2.5M19 12h-4.5l-1 2.5' />
      <path className={styles.spark} d='M12.6 8.2l-1.8 3.6h2.4l-1.8 3.6' />
    </>
  ),
}

/** One supply token. Decorative: its group carries the count. @package */
export function SupplyToken({ kind }: { kind: SupplyTokenKind }) {
  return (
    <svg
      className={styles.token}
      viewBox='0 0 24 24'
      data-kind={kind}
      aria-hidden='true'
      focusable='false'
    >
      {DRAWINGS[kind]}
    </svg>
  )
}
