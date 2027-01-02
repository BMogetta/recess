import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// The floating Friends button sits fixed at the bottom-left corner. In a room
// it must never cover a seat (the local player's own info included) or the
// action bar: the room scrolls above a strip reserved for the button, with a
// real gap, at every size, with the large font preference, and with the
// scroller at its top, middle and end. With the friends entry in the header
// the strip is gone. The pill of an empty seat must not touch the waiting
// text, in English and Spanish, down to 320px. Runs against the dev page
// preview, which renders the room from fixtures.

// The preview's controls float out of the layout, so the room gets the same
// space as in the real app; the tall sizes are windows where the seats do
// not fill the space down to the bottom edge.
const SIZES = [
  [1280, 1000],
  [1280, 800],
  [1280, 720],
  [1024, 1000],
  [1024, 768],
  [768, 1024],
  [640, 800],
  [390, 844],
] as const

const PHONES = [
  [390, 844],
  [360, 740],
  [320, 640],
] as const

const SCENARIOS = [
  'host',
  'guest',
  'private',
  'spectator',
  'five',
  'alone',
  'full',
  'solo',
] as const

const CONTENT = [
  '[data-testid^="player-row-"]',
  '[data-testid^="bot-row-"]',
  '[data-testid^="empty-seat-"]',
  '[data-testid="start-game-btn"]',
  '[data-testid="leave-room-btn"]',
].join(',')

async function open(page: Page, room: string, lang = 'en') {
  await page.goto(`/dev/preview?page=room&theme=dark&lang=${lang}&room=${room}`)
  await page.getByTestId('seat-grid').waitFor()
  await page.getByTestId('friends-btn').waitFor()
  await waitForSettled(page)
}

/**
 * Test ids of the room content that shows under the Friends button right now.
 * What the scrolling room clips is not visible, so only the part of each
 * element inside the room's own box counts.
 */
async function covered(page: Page): Promise<string[]> {
  return page.evaluate(selector => {
    const btn = document.querySelector('[data-testid="friends-btn"]')!.getBoundingClientRect()
    const room = document.querySelector('[data-room-page]')!.getBoundingClientRect()
    return [...document.querySelectorAll(selector)]
      .filter(el => {
        const r = el.getBoundingClientRect()
        const top = Math.max(r.top, room.top)
        const bottom = Math.min(r.bottom, room.bottom)
        return r.left < btn.right && r.right > btn.left && top < btn.bottom && bottom > btn.top
      })
      .map(el => el.getAttribute('data-testid') ?? '?')
  }, CONTENT)
}

/** Scrolls the room (it scrolls inside the page) to `where`. */
async function scrollRoom(page: Page, where: 'top' | 'middle' | 'end') {
  await page.evaluate(w => {
    const root = document.querySelector<HTMLElement>('[data-room-page]')!
    const max = root.scrollHeight - root.clientHeight
    root.scrollTop = w === 'top' ? 0 : w === 'middle' ? max / 2 : max
  }, where)
  await waitForSettled(page)
}

async function gapBelowRoom(page: Page): Promise<number> {
  return page.evaluate(() => {
    const btn = document.querySelector('[data-testid="friends-btn"]')!.getBoundingClientRect()
    const root = document.querySelector('[data-room-page]')!.getBoundingClientRect()
    return btn.top - root.bottom
  })
}

async function expectClear(page: Page) {
  // The room ends above the button, so what scrolls never passes under it.
  expect(await gapBelowRoom(page), 'space between the room and the Friends button').toBeGreaterThan(
    0,
  )
  expect(
    await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight),
    'the page scrolls instead of the room',
  ).toBe(false)
  for (const where of ['top', 'middle', 'end'] as const) {
    await scrollRoom(page, where)
    expect(await covered(page), `covered at the ${where} of the room`).toEqual([])
  }
}

for (const room of SCENARIOS) {
  test.describe(`room (${room})`, () => {
    for (const [width, height] of SIZES) {
      test(`the Friends button covers no seat or action at ${width}x${height}`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height })
        await open(page, room)
        await expectClear(page)
      })
    }
  })
}

test.describe('room with the large font size preference', () => {
  for (const [width, height] of [
    [1280, 800],
    [390, 844],
  ] as const) {
    test(`the Friends button still clears the room at ${width}x${height}`, async ({ page }) => {
      await page.setViewportSize({ width, height })
      await open(page, 'host')
      await page.evaluate(() => document.documentElement.setAttribute('data-font-size', 'large'))
      await waitForSettled(page)
      await expectClear(page)
    })
  }
})

test('the strip is gone with the friends entry in the header', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await open(page, 'host')
  const before = await page.evaluate(
    () => document.querySelector('[data-room-page]')!.getBoundingClientRect().bottom,
  )
  await page.evaluate(() => document.documentElement.setAttribute('data-friends-entry', 'header'))
  await waitForSettled(page)
  const after = await page.evaluate(
    () => document.querySelector('[data-room-page]')!.getBoundingClientRect().bottom,
  )
  expect(after, 'the room reaches the bottom edge').toBeGreaterThan(before + 20)
  expect(after).toBeGreaterThanOrEqual(800 - 1)
})

for (const lang of ['en', 'es']) {
  for (const [width, height] of PHONES) {
    test(`an empty seat's pill clears its waiting text at ${width}px (${lang})`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height })
      await open(page, 'host', lang)
      const boxes = await page.evaluate(() => {
        const rect = (id: string) => {
          const r = document.querySelector(`[data-testid="${id}"]`)!.getBoundingClientRect()
          return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }
        }
        return { pill: rect('empty-seat-pill-0'), text: rect('empty-seat-waiting-0') }
      })
      const { pill, text } = boxes
      const apart =
        pill.left >= text.right ||
        pill.right <= text.left ||
        pill.top >= text.bottom ||
        pill.bottom <= text.top
      expect(apart, 'pill and waiting text do not intersect').toBe(true)
    })
  }
}
