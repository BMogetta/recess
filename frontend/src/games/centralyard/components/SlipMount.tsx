import styles from './SlipMount.module.css'

/** Strip of translucent tape across the top edge of a slip. @package */
export function Tape() {
  return <span className={styles.tape} aria-hidden='true' />
}

/** Punched hole and string loop of a hang tag. @package */
export function HangTag() {
  return (
    <span className={styles.tag} aria-hidden='true'>
      <span className={styles.hole} />
      <svg className={styles.string} viewBox='0 0 18 9' aria-hidden='true'>
        <path d='M9 7.5C8 4 5 2 1 0M9 7.5C11 4 14 2 18 1' />
      </svg>
    </span>
  )
}
