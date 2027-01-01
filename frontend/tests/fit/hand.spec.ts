import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// Own hand cards grow toward the viewer on hover or keyboard focus (dev
// games preview, no backend), stay on screen, and leave their neighbours in
// place. With reduced motion they grow without animating.

const GAMES = ['borderwatch', 'rootaccess', 'centralyard', 'bureaucracy']

async function open(page: Page, game: string, width: number, height: number) {
  await page.setViewportSize({ width, height })
  await page.goto(`/dev/games?game=${game}&scenario=mid&theme=dark&lang=en&frame=app`)
  await page.getByTestId('card-hand-slot-0').waitFor()
  await waitForSettled(page)
}

function poseBox(page: Page, index: number) {
  return page
    .getByTestId(`card-hand-slot-${index}`)
    .locator('[data-card-pose]')
    .evaluate(el => {
      const r = el.getBoundingClientRect()
      return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, width: r.width }
    })
}

/** Resolves once every hand card keeps its box for 200ms. */
async function waitForStillHand(page: Page) {
  // One awaited loop in the page: waitForFunction does not await a promise
  // returned by its predicate, so it cannot poll an async check.
  await page.evaluate(
    () =>
      new Promise<void>((resolve, reject) => {
        const read = () =>
          [...document.querySelectorAll('[data-testid^="card-hand-slot-"] [data-card-pose]')]
            .map(el => {
              const r = el.getBoundingClientRect()
              return `${r.left.toFixed(1)},${r.top.toFixed(1)},${r.width.toFixed(1)}`
            })
            .join(' ')
        const deadline = performance.now() + 10_000
        let last = read()
        const check = () => {
          const now = read()
          if (now === last) return resolve()
          if (performance.now() > deadline) return reject(new Error('the hand never settled'))
          last = now
          setTimeout(check, 200)
        }
        setTimeout(check, 200)
      }),
  )
}

async function slotCount(page: Page) {
  return page.locator('[data-testid^="card-hand-slot-"]').count()
}

for (const game of GAMES) {
  for (const [width, height] of [
    [1280, 800],
    [768, 1024],
  ] as const) {
    test(`${game}: a focused hand card grows and stays on screen at ${width}px`, async ({
      page,
    }) => {
      await open(page, game, width, height)
      const count = await slotCount(page)
      const target = count > 1 ? 1 : 0
      const before = await poseBox(page, target)
      const neighbour = count > 1 ? await poseBox(page, 0) : null

      await page.getByTestId(`card-hand-slot-${target}`).locator('button').first().focus()
      // The pose starts growing a frame or more after the focus: wait for the
      // growth, then for it to stop.
      await expect
        .poll(async () => (await poseBox(page, target)).width / before.width, { message: 'grows' })
        .toBeGreaterThanOrEqual(1.2)
      await waitForSettled(page)
      const after = await poseBox(page, target)

      expect(after.width / before.width, 'grows').toBeGreaterThanOrEqual(1.2)
      expect(after.top, 'top on screen').toBeGreaterThanOrEqual(0)
      expect(after.bottom, 'bottom on screen').toBeLessThanOrEqual(height + 1)
      // Nothing on the table paints over the grown card.
      const covered = await page.evaluate(
        ({ box, index }) => {
          const points = [
            [0.12, 0.08],
            [0.88, 0.08],
            [0.5, 0.5],
            [0.12, 0.6],
            [0.88, 0.6],
          ]
          return points.filter(([fx, fy]) => {
            const el = document.elementFromPoint(
              box.left + (box.right - box.left) * fx,
              box.top + (box.bottom - box.top) * fy,
            )
            return !el?.closest(`[data-testid="card-hand-slot-${index}"]`)
          }).length
        },
        { box: after, index: target },
      )
      expect(covered, 'points of the grown card covered by something else').toBe(0)
      if (neighbour) {
        const n = await poseBox(page, 0)
        // The neighbour may tilt a little aside but stays put and reachable.
        expect(Math.abs(n.left - neighbour.left), 'neighbour stays in reach').toBeLessThan(40)
        expect(n.left, 'neighbour on screen').toBeGreaterThanOrEqual(0)
      }
    })
  }

  test(`${game}: a hovered hand card grows instantly with reduced motion`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await open(page, game, 1280, 800)
    // Hover only once the hand has stopped moving: a late relayout or
    // re-sort can carry the hovered card away from slot 0 or from under the
    // pointer.
    await waitForStillHand(page)
    const before = await poseBox(page, 0)
    // Read the card on every frame, starting before the hover, and keep the
    // first frame whose size differs from the resting one. A fixed delay
    // after the hover is not enough on a loaded CI runner, where the frame
    // that applies the new pose can come late. With reduced motion that
    // first changed frame already shows the full size; an animated pose
    // would show a small first step.
    // The watcher is installed (awaited) before the hover starts; returning
    // a plain object keeps evaluateHandle from waiting on the promise.
    const watcher = await page.getByTestId('card-hand-slot-0').evaluateHandle(
      (slot, restWidth) => ({
        done: new Promise<{ inspected: boolean; width: number }>(resolve => {
          const pose = slot.querySelector('[data-card-pose]')
          const started = performance.now()
          const tick = () => {
            const width = pose?.getBoundingClientRect().width ?? 0
            const inspected = slot.hasAttribute('data-inspected')
            if (Math.abs(width - restWidth) > 0.5 || performance.now() - started > 15_000) {
              resolve({ inspected, width })
              return
            }
            requestAnimationFrame(tick)
          }
          requestAnimationFrame(tick)
        }),
      }),
      before.width,
    )
    await page.getByTestId('card-hand-slot-0').locator('[data-card-pose]').hover()
    const { inspected, width } = await watcher.evaluate(w => w.done)
    expect(inspected, 'the hovered card is inspected').toBe(true)
    expect(width / before.width, 'first changed frame shows the full size').toBeGreaterThanOrEqual(
      1.2,
    )
  })
}
