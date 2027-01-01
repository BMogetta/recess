import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// The floating Friends button sits fixed at the bottom-left corner. In a room
// it must never cover a seat (the local player's own info included) or the
// action bar: checked with the page at rest at the top when it does not
// scroll, and always with the page scrolled to its end. Runs against the dev
// page preview, which renders the room from fixtures.

// The preview's own toolbar takes about 160px above the page, so the tall
// sizes stand for a real window where the seats fill the space down to the
// bottom edge.
const SIZES = [
  [1280, 1000],
  [1280, 800],
  [1280, 720],
  [1024, 1000],
  [1024, 768],
  [768, 1024],
  [390, 844],
] as const

const SCENARIOS = ['host', 'guest', 'five', 'alone', 'full', 'solo'] as const

const CONTENT = [
  '[data-testid^="player-row-"]',
  '[data-testid^="bot-row-"]',
  '[data-testid^="empty-seat-"]',
  '[data-testid="start-game-btn"]',
  '[data-testid="leave-room-btn"]',
].join(',')

async function open(page: Page, room: string) {
  await page.goto(`/dev/preview?page=room&theme=dark&lang=en&room=${room}`)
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

for (const room of SCENARIOS) {
  test.describe(`room (${room})`, () => {
    for (const [width, height] of SIZES) {
      test(`the Friends button covers no seat or action at ${width}x${height}`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height })
        await open(page, room)

        // The room ends above the button, so what scrolls never passes under it.
        const gap = await page.evaluate(() => {
          const btn = document.querySelector('[data-testid="friends-btn"]')!.getBoundingClientRect()
          const root = document.querySelector('[data-room-page]')!.getBoundingClientRect()
          return btn.top - root.bottom
        })
        expect(gap, 'space between the room and the Friends button').toBeGreaterThanOrEqual(0)
        expect(
          await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight),
          'the page scrolls instead of the room',
        ).toBe(false)

        for (const where of ['top', 'middle', 'end'] as const) {
          await scrollRoom(page, where)
          expect(await covered(page), `covered at the ${where} of the room`).toEqual([])
        }
      })
    }
  })
}
