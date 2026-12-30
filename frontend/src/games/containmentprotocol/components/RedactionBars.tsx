import styles from './RedactionBars.module.css'

/** Redaction bars over the part of a record the viewer may not read. @package */
export function RedactionBars({ className }: { className?: string }) {
  return (
    <svg
      className={className ? `${styles.bars} ${className}` : styles.bars}
      viewBox='0 0 24 10'
      preserveAspectRatio='none'
      aria-hidden='true'
    >
      <rect className={styles.bar} x='0' y='1' width='24' height='3' />
      <rect className={styles.bar} x='0' y='6' width='15' height='3' />
    </svg>
  )
}
