import { expect, type Page, test } from '@playwright/test'

// Every game screen must fit the viewport: no page scroll at common desktop
// sizes, and the board and the own hand on screen at tablet and phone widths
// too. Runs against the dev games preview with frame=app, which reproduces
// the real app header above the game.

const GAMES: Record<string, string[]> = {
  borderwatch: [
    'mid',
    'claimable',
    'ordersTargeting',
    'scoutReturn',
    'postStates',
    'gameOver',
    'spectator',
  ],
  rootaccess: ['mid', 'myTurn', 'gameOver', 'spectator'],
  centralyard: ['mid', 'fullHand', 'gameOver', 'spectator'],
  containmentprotocol: ['mid', 'finalRound', 'victory', 'spectator'],
  tictactoe: ['mid', 'gameOver'],
}

const DESKTOP = [
  [1280, 720],
  [1366, 768],
  [1440, 900],
  [1470, 956],
  [1920, 1080],
] as const
const NARROW = [
  [768, 1024],
  [640, 960],
] as const

interface Box {
  top: number
  bottom: number
  height: number
}

async function measure(page: Page) {
  return page.evaluate(() => {
    const box = (sel: string): Box | null => {
      const el = document.querySelector(sel)
      if (!el) return null
      const r = el.getBoundingClientRect()
      return { top: r.top, bottom: r.bottom, height: r.height }
    }
    const board = document.querySelector<HTMLElement>('[data-testid="gv-board"]')
    return {
      scrollHeight: document.documentElement.scrollHeight,
      scrollWidth: document.documentElement.scrollWidth,
      innerHeight: window.innerHeight,
      innerWidth: window.innerWidth,
      board: box('[data-testid="gv-board"]'),
      hand: box('[data-testid="gv-hand"]'),
      boardOverflow: board ? board.scrollHeight - board.clientHeight : 0,
    }
  })
}

function onScreen(b: Box | null, innerHeight: number) {
  return b !== null && b.height > 0 && b.top >= 0 && b.bottom <= innerHeight + 1
}

async function open(page: Page, game: string, scenario: string, theme = 'dark', lang = 'en') {
  await page.goto(
    `/dev/games?game=${game}&scenario=${scenario}&theme=${theme}&lang=${lang}&frame=app`,
  )
  await page.getByTestId('gv-board').waitFor()
  // Let fonts and the card kit's layout settle.
  await page.waitForTimeout(300)
}

for (const [game, scenarios] of Object.entries(GAMES)) {
  test.describe(game, () => {
    for (const scenario of scenarios) {
      for (const [width, height] of DESKTOP) {
        test(`${scenario} fits ${width}x${height} without page scroll`, async ({ page }) => {
          await page.setViewportSize({ width, height })
          await open(page, game, scenario)
          const m = await measure(page)
          expect(m.scrollHeight, 'page scrolls vertically').toBeLessThanOrEqual(m.innerHeight)
          expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
          expect(onScreen(m.board, m.innerHeight), 'board on screen').toBe(true)
          if (m.hand) expect(onScreen(m.hand, m.innerHeight), 'hand on screen').toBe(true)
          expect(m.boardOverflow, 'board needs internal scroll').toBeLessThanOrEqual(1)
        })
      }
      for (const [width, height] of NARROW) {
        test(`${scenario} keeps board and hand reachable at ${width}px`, async ({ page }) => {
          await page.setViewportSize({ width, height })
          await open(page, game, scenario)
          const m = await measure(page)
          expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
          expect(onScreen(m.board, m.innerHeight), 'board on screen').toBe(true)
          if (m.hand) expect(onScreen(m.hand, m.innerHeight), 'hand on screen').toBe(true)
        })
      }
    }

    // Longer Spanish strings and every skin at the tightest desktop size.
    for (const theme of ['light', 'slate', 'ivory']) {
      test(`mid fits 1280x720 in ${theme}, Spanish`, async ({ page }) => {
        await page.setViewportSize({ width: 1280, height: 720 })
        await open(page, game, 'mid', theme, 'es')
        const m = await measure(page)
        expect(m.scrollHeight).toBeLessThanOrEqual(m.innerHeight)
        expect(onScreen(m.board, m.innerHeight)).toBe(true)
      })
    }
  })
}
