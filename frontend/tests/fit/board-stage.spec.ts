import { expect, type Page, test } from '@playwright/test'

// BoardStage interaction on the Borderwatch table (dev games preview, no
// backend): fit without scrollbars, zoom by controls, keys and ctrl + wheel,
// drag to pan, and board clicks that still work.

async function open(page: Page, scenario = 'mid', width = 1440, height = 900) {
  await page.setViewportSize({ width, height })
  await page.goto(`/dev/games?game=borderwatch&scenario=${scenario}&theme=dark&lang=en&frame=app`)
  await page.getByTestId('bw-stage-viewport').waitFor()
  await page.waitForTimeout(300)
}

function stage(page: Page) {
  return page.getByTestId('bw-stage-viewport')
}

async function zoom(page: Page) {
  return Number(await stage(page).getAttribute('data-zoom'))
}

async function transform(page: Page) {
  return page.getByTestId('bw-stage-content').evaluate(el => (el as HTMLElement).style.transform)
}

test('fits the whole board inside the stage with no scrollbars', async ({ page }) => {
  for (const [w, h] of [
    [1440, 900],
    [1280, 720],
    [640, 960],
  ] as const) {
    await open(page, 'mid', w, h)
    const m = await page.evaluate(() => {
      const vp = document.querySelector<HTMLElement>('[data-testid="bw-stage-viewport"]')
      const board = document.querySelector<HTMLElement>('[data-testid="bw-board"]')
      if (!vp || !board) return null
      const v = vp.getBoundingClientRect()
      const b = board.getBoundingClientRect()
      return {
        scrolls: vp.scrollWidth > vp.clientWidth + 1 || vp.scrollHeight > vp.clientHeight + 1,
        overflow: getComputedStyle(vp).overflow,
        inside:
          b.left >= v.left - 1 &&
          b.right <= v.right + 1 &&
          b.top >= v.top - 1 &&
          b.bottom <= v.bottom + 1,
      }
    })
    expect(m, `${w}x${h}`).not.toBeNull()
    expect(m?.overflow, `${w}x${h}`).toMatch(/hidden|clip/)
    expect(m?.inside, `board inside the stage at ${w}x${h}`).toBe(true)
    expect(await zoom(page)).toBe(1)
  }
})

test('zooms with the controls, pans by dragging and fits again', async ({ page }) => {
  await open(page)
  await expect(page.getByTestId('bw-stage-zoom-out')).toBeDisabled()
  await page.getByTestId('bw-stage-zoom-in').click()
  await page.getByTestId('bw-stage-zoom-in').click()
  expect(await zoom(page)).toBeCloseTo(1.5625, 2)
  await expect(stage(page)).toHaveAttribute('data-pannable', 'true')

  const before = await transform(page)
  const box = await stage(page).boundingBox()
  if (!box) throw new Error('no stage box')
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2 + 200, box.y + box.height / 2 + 60, { steps: 8 })
  await page.mouse.up()
  expect(await transform(page)).not.toBe(before)

  await page.getByTestId('bw-stage-fit').click()
  expect(await zoom(page)).toBe(1)
  await expect(page.getByTestId('bw-stage-fit')).toBeDisabled()
})

test('zooms around the cursor with ctrl + wheel and with the keyboard', async ({ page }) => {
  await open(page)
  const box = await stage(page).boundingBox()
  if (!box) throw new Error('no stage box')
  await page.mouse.move(box.x + 200, box.y + 150)
  await page.keyboard.down('Control')
  await page.mouse.wheel(0, -200)
  await page.keyboard.up('Control')
  await expect.poll(() => zoom(page)).toBeGreaterThan(1)

  await stage(page).focus()
  await page.keyboard.press('0')
  expect(await zoom(page)).toBe(1)
  await page.keyboard.press('+')
  expect(await zoom(page)).toBeCloseTo(1.25, 2)
  const before = await transform(page)
  await page.keyboard.press('ArrowRight')
  await expect.poll(() => transform(page)).not.toBe(before)
  await page.keyboard.press('-')
  expect(await zoom(page)).toBe(1)
})

test('board clicks still play a card, and a drag over a target does not', async ({ page }) => {
  await open(page)
  const hand = page.getByTestId('card-hand')
  await hand.getByRole('button', { name: 'Crimson 6' }).click()

  // Zoomed in, a press that travels pans instead of placing the card.
  await page.getByTestId('bw-stage-zoom-in').click()
  const target = page.getByTestId('bw-side-4-me')
  const box = await target.boundingBox()
  if (!box) throw new Error('no target box')
  await page.mouse.move(box.x + box.width / 2, box.y + 20)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2 + 60, box.y + 40, { steps: 6 })
  await page.mouse.up()
  await expect(page.getByTestId('bw-side-4-me-card-0')).toHaveCount(0)

  // Back at fit, a plain click places it.
  await page.getByTestId('bw-stage-fit').click()
  await page.waitForTimeout(250)
  await page.getByTestId('bw-side-4-me').click()
  await expect(page.getByTestId('bw-side-4-me-card-0')).toBeVisible()
})

test('keeps the zoom controls in the top-left corner, clear of the board and seats', async ({
  page,
}) => {
  for (const [w, h] of [
    [1440, 900],
    [1024, 768],
    [768, 1024],
    [390, 844],
  ] as const) {
    await open(page, 'mid', w, h)
    const m = await page.evaluate(() => {
      const rect = (id: string) =>
        document.querySelector(`[data-testid="${id}"]`)?.getBoundingClientRect() ?? null
      const controls = document
        .querySelector('[data-testid="bw-stage-zoom-in"]')
        ?.closest('[role="group"]')
        ?.getBoundingClientRect()
      return {
        controls: controls ?? null,
        stage: rect('bw-stage-viewport'),
        others: {
          board: rect('bw-board'),
          opponent: rect('bw-panel-opp'),
          seat: rect('bw-local-panel'),
          status: rect('bw-status'),
        },
      }
    })
    const c = m.controls
    const s = m.stage
    if (!c || !s) throw new Error(`no controls or stage at ${w}x${h}`)
    expect(c.left - s.left, `left gap at ${w}x${h}`).toBeLessThan(24)
    expect(c.top - s.top, `top gap at ${w}x${h}`).toBeLessThan(24)
    for (const [name, o] of Object.entries(m.others)) {
      if (!o) throw new Error(`no ${name} at ${w}x${h}`)
      const overlaps = c.left < o.right && c.right > o.left && c.top < o.bottom && c.bottom > o.top
      expect(overlaps, `controls overlap the ${name} at ${w}x${h}`).toBe(false)
    }
  }
})
