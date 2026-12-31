import { useId, useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { RatingPoint } from '@/lib/schema-generated.zod'
import { testId } from '@/utils/testId'
import { type ChartBox, linePath, plotPoints, yOf, yScale } from './chartMath'
import styles from './PlayerStats.module.css'

interface Props {
  points: RatingPoint[]
  /** Rating before the first point (the baseline of the first change). */
  startRating: number
  /** Rated games in total; points are the newest of them. */
  total: number
}

const HEIGHT = 200
const PAD = { top: 16, right: 16, bottom: 28, left: 44 }

/**
 * Line chart of the display rating after each rated game, drawn as plain
 * SVG at the container's pixel width so labels keep their size. The SVG is
 * one labelled image; the same data is a table behind the toggle below it.
 */
export function RatingChart({ points, startRating, total }: Props) {
  const { t, i18n } = useTranslation()
  const tableId = useId()
  const [showTable, setShowTable] = useState(false)
  const wrapRef = useRef<HTMLDivElement>(null)
  const width = useWidth(wrapRef, 600)

  const values = points.map(p => p.rating)
  const firstGame = total - points.length + 1
  const box: ChartBox = { width, height: HEIGHT, pad: PAD }
  const { min, max, ticks } = yScale([startRating, ...values])
  const plotted = plotPoints(values, box, min, max)
  const last = plotted[plotted.length - 1]
  const latest = values[values.length - 1]
  const date = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium' })

  const summary = t('profile.stats.chartSummary', {
    count: points.length,
    from: startRating,
    to: latest,
    low: Math.min(...values),
    high: Math.max(...values),
  })

  return (
    <div className={styles.chartBlock}>
      <div ref={wrapRef} className={styles.chartWrap}>
        <svg
          className={styles.chart}
          width={width}
          height={HEIGHT}
          viewBox={`0 0 ${width} ${HEIGHT}`}
          role='img'
          aria-label={summary}
          {...testId('rating-chart')}
        >
          {ticks.map(v => {
            const y = yOf(v, box, min, max)
            return (
              <g key={v}>
                <line
                  className={styles.gridLine}
                  x1={PAD.left}
                  x2={width - PAD.right}
                  y1={y}
                  y2={y}
                />
                <text
                  className={styles.axisLabel}
                  x={PAD.left - 8}
                  y={y}
                  dy='0.32em'
                  textAnchor='end'
                >
                  {v}
                </text>
              </g>
            )
          })}
          <text
            className={styles.axisLabel}
            x={PAD.left}
            y={HEIGHT - 8}
            textAnchor={plotted.length === 1 ? 'middle' : 'start'}
            dx={plotted.length === 1 ? plotted[0].x - PAD.left : 0}
          >
            {t('profile.stats.gameNumber', { n: firstGame })}
          </text>
          {plotted.length > 1 && (
            <text
              className={styles.axisLabel}
              x={width - PAD.right}
              y={HEIGHT - 8}
              textAnchor='end'
            >
              {t('profile.stats.gameNumber', { n: total })}
            </text>
          )}
          <path className={styles.line} d={linePath(plotted)} />
          {plotted.length <= 30 &&
            plotted.map((p, i) => (
              <circle key={firstGame + i} className={styles.dot} cx={p.x} cy={p.y} r={2.5} />
            ))}
          {last && <circle className={styles.lastDot} cx={last.x} cy={last.y} r={4.5} />}
        </svg>
      </div>

      <button
        type='button'
        className={`btn btn-ghost btn-sm ${styles.tableToggle}`}
        aria-expanded={showTable}
        aria-controls={tableId}
        onClick={() => setShowTable(v => !v)}
        {...testId('rating-history-table-toggle')}
      >
        {showTable ? t('profile.stats.hideTable') : t('profile.stats.showTable')}
      </button>

      {/* A scrolling region must be focusable so keyboard users can scroll it (axe scrollable-region-focusable). */}
      <section
        id={tableId}
        hidden={!showTable}
        className={styles.tableWrap}
        aria-label={t('profile.stats.ratingHistory')}
        // biome-ignore lint/a11y/noNoninteractiveTabindex: the table scrolls; focus lets the keyboard scroll it
        tabIndex={0}
      >
        <table className={styles.table} {...testId('rating-history-table')}>
          <caption className={styles.srOnly}>{summary}</caption>
          <thead>
            <tr>
              <th scope='col'>{t('profile.stats.game')}</th>
              <th scope='col'>{t('profile.stats.date')}</th>
              <th scope='col'>{t('profile.stats.rating')}</th>
              <th scope='col'>{t('profile.stats.change')}</th>
            </tr>
          </thead>
          <tbody>
            {points
              .map((p, i) => {
                const before = i === 0 ? startRating : points[i - 1].rating
                const change = p.rating - before
                return (
                  <tr key={firstGame + i}>
                    <td>{firstGame + i}</td>
                    <td>{date.format(new Date(p.created_at))}</td>
                    <td>{p.rating}</td>
                    <td>{change > 0 ? `+${change}` : change === 0 ? '0' : `${change}`}</td>
                  </tr>
                )
              })
              .reverse()}
          </tbody>
        </table>
      </section>
    </div>
  )
}

/**
 * Width of the element in CSS pixels, tracking resizes. Measured before
 * paint, so a phone never shows the chart at the fallback width first.
 */
function useWidth(ref: React.RefObject<HTMLElement | null>, fallback: number): number {
  const [width, setWidth] = useState(fallback)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const measure = () => {
      const w = Math.floor(el.getBoundingClientRect().width)
      if (w > 0) setWidth(w)
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [ref])
  return width
}
