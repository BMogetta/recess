/**
 * Pure geometry of the rating history chart: scales, ticks and the line
 * path. Kept free of React and the DOM so it is unit tested directly.
 */

export interface ChartBox {
  width: number
  height: number
  /** Inner padding: room for the y labels (left) and the x labels (bottom). */
  pad: { top: number; right: number; bottom: number; left: number }
}

export interface PlotPoint {
  x: number
  y: number
  value: number
}

/** "Nice" step (1, 2 or 5 times a power of ten) for about `count` ticks. */
export function niceStep(span: number, count: number): number {
  if (!(span > 0) || count < 1) return 1
  const raw = span / count
  const pow = 10 ** Math.floor(Math.log10(raw))
  const unit = raw / pow
  const nice = unit <= 1 ? 1 : unit <= 2 ? 2 : unit <= 5 ? 5 : 10
  return nice * pow
}

/**
 * The y domain and its ticks: every value fits, the bounds land on ticks,
 * and a flat series still gets a visible band around it.
 */
export function yScale(
  values: number[],
  tickCount = 4,
): { min: number; max: number; ticks: number[] } {
  if (values.length === 0) return { min: 0, max: 1, ticks: [0, 1] }
  let lo = Math.min(...values)
  let hi = Math.max(...values)
  if (hi - lo < 10) {
    lo -= 5
    hi += 5
  }
  const step = niceStep(hi - lo, tickCount)
  const min = Math.floor(lo / step) * step
  const max = Math.ceil(hi / step) * step
  const ticks: number[] = []
  for (let v = min; v <= max + step / 2; v += step) ticks.push(Math.round(v * 1e6) / 1e6)
  return { min, max, ticks }
}

/** Places each value: evenly spaced in x (one slot per game), scaled in y. */
export function plotPoints(values: number[], box: ChartBox, min: number, max: number): PlotPoint[] {
  const innerW = Math.max(box.width - box.pad.left - box.pad.right, 1)
  const innerH = Math.max(box.height - box.pad.top - box.pad.bottom, 1)
  const span = max - min || 1
  const n = values.length
  return values.map((value, i) => ({
    x: box.pad.left + (n === 1 ? innerW / 2 : (i / (n - 1)) * innerW),
    y: box.pad.top + (1 - (value - min) / span) * innerH,
    value,
  }))
}

/** The SVG path through the points, or '' when there are none. */
export function linePath(points: PlotPoint[]): string {
  return points.map((p, i) => `${i === 0 ? 'M' : 'L'}${round(p.x)} ${round(p.y)}`).join(' ')
}

/** y of a domain value inside the box (for grid lines and tick labels). */
export function yOf(value: number, box: ChartBox, min: number, max: number): number {
  const innerH = Math.max(box.height - box.pad.top - box.pad.bottom, 1)
  return box.pad.top + (1 - (value - min) / (max - min || 1)) * innerH
}

function round(n: number): number {
  return Math.round(n * 10) / 10
}
