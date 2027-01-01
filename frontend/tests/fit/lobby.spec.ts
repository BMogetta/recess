import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// The lobby leaderboard must show every column without scrolling sideways at
// desktop and tablet widths, and on phones keep only rank, player, rating
// and win rate instead of scrolling. Runs against the dev page preview, which
// renders the lobby from fixtures (eight leaderboard rows, one with a bot
// badge, and three open rooms).

const WIDE = [
  [1280, 800],
  [1024, 768],
  [768, 1024],
] as const
const PHONE = [390, 844] as const

const ALL_COLUMNS = 8
const PHONE_COLUMNS = 4

async function open(page: Page, lang: string) {
  await page.goto(`/dev/preview?page=lobby&theme=dark&lang=${lang}`)
  await page.getByTestId('leaderboard-table').waitFor()
  await page.getByTestId('lobby-room-list').waitFor()
  // Let fonts settle: they change the table's natural width.
  await waitForSettled(page)
}

async function measure(page: Page) {
  return page.evaluate(() => {
    const table = document.querySelector<HTMLElement>('[data-testid="leaderboard-table"]')!
    const box = table.parentElement!
    const rooms = document.querySelector<HTMLElement>('[data-testid="lobby-room-list"]')!
    const visible = (el: Element) => getComputedStyle(el).display !== 'none'
    return {
      tableOverflow: box.scrollWidth - box.clientWidth,
      roomsOverflow: rooms.scrollWidth - rooms.clientWidth,
      pageOverflow: document.documentElement.scrollWidth - window.innerWidth,
      columns: [...table.querySelectorAll('thead th')].filter(visible).length,
      winRateShown: [...table.querySelectorAll('[data-testid^="leaderboard-winrate-"]')].every(
        visible,
      ),
    }
  })
}

for (const lang of ['en', 'es']) {
  test.describe(`lobby (${lang})`, () => {
    for (const [width, height] of WIDE) {
      test(`leaderboard shows every column without scroll at ${width}px`, async ({ page }) => {
        await page.setViewportSize({ width, height })
        await open(page, lang)
        const m = await measure(page)
        expect(m.columns, 'visible leaderboard columns').toBe(ALL_COLUMNS)
        expect(m.tableOverflow, 'leaderboard scrolls horizontally').toBeLessThanOrEqual(0)
        expect(m.roomsOverflow, 'room list scrolls horizontally').toBeLessThanOrEqual(0)
        expect(m.pageOverflow, 'page scrolls horizontally').toBeLessThanOrEqual(0)
      })
    }

    test(`leaderboard drops secondary columns instead of scrolling at ${PHONE[0]}px`, async ({
      page,
    }) => {
      await page.setViewportSize({ width: PHONE[0], height: PHONE[1] })
      await open(page, lang)
      const m = await measure(page)
      expect(m.columns, 'visible leaderboard columns').toBe(PHONE_COLUMNS)
      expect(m.winRateShown, 'win rate visible').toBe(true)
      expect(m.tableOverflow, 'leaderboard scrolls horizontally').toBeLessThanOrEqual(0)
      expect(m.roomsOverflow, 'room list scrolls horizontally').toBeLessThanOrEqual(0)
      expect(m.pageOverflow, 'page scrolls horizontally').toBeLessThanOrEqual(0)
    })
  })
}
