import { testId } from '@/utils/testId'
import styles from './Settings.module.css'

/** A labelled on/off switch row of a settings panel. */
export function ToggleRow({
  label,
  description,
  checked,
  onChange,
  disabled,
  tid,
}: {
  label: string
  description?: string
  checked: boolean
  onChange: (v: boolean) => void
  disabled?: boolean
  tid?: string
}) {
  return (
    <div className={`${styles.row} ${disabled ? styles.rowDisabled : ''}`}>
      <div className={styles.rowLabel}>
        <span>{label}</span>
        {description && <span className={styles.rowDesc}>{description}</span>}
      </div>
      <button
        type='button'
        role='switch'
        aria-checked={checked}
        className={`${styles.toggle} ${checked ? styles.toggleOn : ''}`}
        onClick={() => !disabled && onChange(!checked)}
        disabled={disabled}
        aria-label={label}
        {...(tid ? testId(tid) : {})}
      >
        <span className={styles.toggleThumb} />
      </button>
    </div>
  )
}
