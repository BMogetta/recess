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
    const before = await poseBox(page, 0)
    await page.getByTestId('card-hand-slot-0').locator('[data-card-pose]').hover()
    await page.waitForTimeout(60)
    const after = await poseBox(page, 0)
    expect(after.width / before.width).toBeGreaterThanOrEqual(1.2)
  })
}
