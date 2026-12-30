import styles from './BuildDiagram.module.css'

/** Steps of a system, in build order. @package */
export const BUILD_STEPS = [1, 2, 3, 4, 5] as const

/**
 * Build diagram: the five modules of a system on a wire, filled up to this
 * card's value, with a ring on the value itself.
 * @package
 */
export function BuildDiagram({ value, className }: { value: number; className?: string }) {
  return (
    <svg
      className={className ? `${styles.diagram} ${className}` : styles.diagram}
      viewBox='0 0 86 24'
      aria-hidden='true'
      data-value={value}
    >
      <path className={styles.wire} d='M0 10h86' />
      {BUILD_STEPS.map(step => {
        const x = 4 + (step - 1) * 19.5
        return (
          <g key={step} data-built={step <= value}>
            <rect
              className={step <= value ? styles.built : styles.pending}
              x={x}
              y='6'
              width='8'
              height='8'
              rx='1'
            />
            {step === value && (
              <rect className={styles.ring} x={x - 2} y='4' width='12' height='12' rx='2' />
            )}
            <text className={styles.digit} x={x + 4} y='21'>
              {step}
            </text>
          </g>
        )
      })}
    </svg>
  )
}
