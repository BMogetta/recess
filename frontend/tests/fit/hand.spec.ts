import { expect, type Page, test } from '@playwright/test'

// Own hand cards grow toward the viewer on hover or keyboard focus (dev
// games preview, no backend), stay on screen, and leave their neighbours in
// place. With reduced motion they grow without animating.

const GAMES = ['borderwatch', 'rootaccess', 'centralyard']

async function open(page: Page, game: string, width: number, height: number) {
  await page.setViewportSize({ width, height })
  await page.goto(`/dev/games?game=${game}&scenario=mid&theme=dark&lang=en&frame=app`)
  await page.getByTestId('card-hand-slot-0').waitFor()
  await page.waitForTimeout(400)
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
  await page.waitForFunction(
    () =>
      new Promise<boolean>(resolve => {
        const read = () =>
          [...document.querySelectorAll('[data-testid^="card-hand-slot-"] [data-card-pose]')]
            .map(el => {
              const r = el.getBoundingClientRect()
              return `${r.left.toFixed(1)},${r.top.toFixed(1)},${r.width.toFixed(1)}`
            })
            .join(' ')
        const first = read()
        setTimeout(() => resolve(read() === first), 200)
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
      await page.waitForTimeout(700)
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
    await page.getByTestId('card-hand-slot-0').locator('[data-card-pose]').hover()
    // Wait on the hover state itself, then measure the card two frames
    // later, all inside the page so no round trip delays the reading: with
    // reduced motion the pose jumps, so it is already grown, where an
    // animated pose would still be on its way.
    const { inspected, width } = await page.getByTestId('card-hand-slot-0').evaluate(
      slot =>
        new Promise<{ inspected: boolean; width: number }>(resolve => {
          const pose = slot.querySelector('[data-card-pose]')
          const measure = (inspected: boolean) =>
            requestAnimationFrame(() =>
              requestAnimationFrame(() =>
                resolve({ inspected, width: pose?.getBoundingClientRect().width ?? 0 }),
              ),
            )
          if (slot.hasAttribute('data-inspected')) return measure(true)
          const timer = setTimeout(() => {
            observer.disconnect()
            resolve({ inspected: false, width: 0 })
          }, 2000)
          const observer = new MutationObserver(() => {
            if (!slot.hasAttribute('data-inspected')) return
            observer.disconnect()
            clearTimeout(timer)
            measure(true)
          })
          observer.observe(slot, { attributes: true, attributeFilter: ['data-inspected'] })
        }),
    )
    expect(inspected, 'the hovered card is inspected').toBe(true)
    expect(width / before.width).toBeGreaterThanOrEqual(1.2)
  })
}
