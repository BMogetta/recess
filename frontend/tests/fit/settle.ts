import type { Page } from '@playwright/test'

/** What the fit specs measure: test ids, card poses and FitText's text. */
const WATCHED = '[data-testid], [data-card-pose], [data-fit-text] > span'

/** Consecutive unchanged frames that count as settled. */
const STILL_FRAMES = 5

/**
 * Resolves once the page has settled: fonts loaded, every finite CSS or Web
 * Animation finished, and the box of every element matching `selector`
 * unchanged for a few consecutive frames. The frame check covers what has no
 * Animation object: the card kit's springs, FitText refits on font load and
 * resize, a board stage refitting after a layout change. Rejects when the
 * page is still moving after `timeout` ms, so a layout that never settles
 * fails instead of being measured mid-move.
 *
 * Pass `animations: false` to rely on the frame check alone, for a view that
 * runs a long finite animation the measurement does not depend on (a round
 * summary's auto-dismiss countdown, which would close the dialog first).
 */
export async function waitForSettled(
  page: Page,
  {
    selector = WATCHED,
    timeout = 10_000,
    animations = true,
  }: { selector?: string; timeout?: number; animations?: boolean } = {},
): Promise<void> {
  // One awaited loop in the page: waitForFunction does not await a promise
  // returned by its predicate.
  await page.evaluate(
    async ({ selector, timeout, animations, stillFrames }) => {
      const deadline = performance.now() + timeout
      const frame = () => new Promise(r => requestAnimationFrame(r))
      const read = () =>
        [...document.querySelectorAll(selector)]
          .map(el => {
            const r = el.getBoundingClientRect()
            return `${r.left.toFixed(1)},${r.top.toFixed(1)},${r.width.toFixed(1)},${r.height.toFixed(1)}`
          })
          .join(' ')
      await document.fonts.ready
      let last = ''
      let still = 0
      while (still < stillFrames) {
        if (performance.now() > deadline) throw new Error('the page never settled')
        const finite = (animations ? document.getAnimations() : []).filter(
          a => a.playState === 'running' && a.effect?.getComputedTiming().endTime !== Infinity,
        )
        if (finite.length > 0) {
          await Promise.race([
            Promise.all(finite.map(a => a.finished.catch(() => undefined))),
            new Promise(r => setTimeout(r, Math.max(0, deadline - performance.now()))),
          ])
          still = 0
        }
        await frame()
        const now = read()
        still = now === last ? still + 1 : 0
        last = now
      }
    },
    { selector, timeout, animations, stillFrames: STILL_FRAMES },
  )
}
