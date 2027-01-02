import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// Every game screen must fit the viewport: no page scroll at common desktop
// sizes, and the board and the own hand on screen at tablet and phone widths
// too. Runs against the dev games preview, which renders a stand-in of the
// real app header above the game and keeps its own controls out of the
// layout.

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
  bureaucracy: ['start', 'mid', 'myTurn', 'opponentTurn', 'gameOver', 'spectator'],
  forgedprovenance: ['start', 'mid', 'myTurn', 'opponentTurn', 'gameOver', 'spectator'],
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

// FIT_TABLE_TILT=tilted runs the whole suite on the tilted table (the table
// perspective preference); the tilted block below covers it in CI.
const SUITE_TILT = process.env.FIT_TABLE_TILT === 'tilted'

async function tiltTable(page: Page, settle = true) {
  await page.evaluate(() => document.documentElement.setAttribute('data-table-tilt', 'tilted'))
  // The plane eases into the tilt; measure once it has settled.
  if (settle) await waitForSettled(page)
}

async function open(
  page: Page,
  game: string,
  scenario: string,
  theme = 'dark',
  lang = 'en',
  tilt = SUITE_TILT,
  settle = true,
) {
  await page.goto(
    `/dev/games?game=${game}&scenario=${scenario}&theme=${theme}&lang=${lang}`,
  )
  await page.getByTestId('gv-board').waitFor()
  // Let fonts and the card kit's layout settle.
  if (settle) await waitForSettled(page)
  if (tilt) await tiltTable(page, settle)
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

    // The hand card size preference (Settings > Appearance) grows or shrinks
    // the own hand; the screen must still fit with either extreme.
    for (const size of ['small', 'large']) {
      for (const [width, height] of [[1280, 720], ...NARROW] as const) {
        test(`mid fits ${width}x${height} with ${size} hand cards`, async ({ page }) => {
          await page.setViewportSize({ width, height })
          await open(page, game, 'mid')
          await page.evaluate(s => document.documentElement.setAttribute('data-hand-size', s), size)
          await waitForSettled(page)
          const m = await measure(page)
          if (width >= 1280) {
            expect(m.scrollHeight, 'page scrolls vertically').toBeLessThanOrEqual(m.innerHeight)
          }
          expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
          expect(onScreen(m.board, m.innerHeight), 'board on screen').toBe(true)
          if (m.hand) expect(onScreen(m.hand, m.innerHeight), 'hand on screen').toBe(true)
        })
      }
    }
  })
}

// The tilted table (table perspective preference) leans the felt and the far
// seat away; the screen must fit just as the flat one does, phones included.
test.describe('tilted table', () => {
  for (const [game, scenarios] of Object.entries(GAMES)) {
    for (const scenario of scenarios) {
      for (const [width, height] of [[1280, 720], ...NARROW, [390, 844]] as const) {
        test(`${game} ${scenario} fits ${width}x${height} tilted`, async ({ page }) => {
          await page.setViewportSize({ width, height })
          await open(page, game, scenario, 'dark', 'en', true)
          const m = await measure(page)
          if (width >= 1280) {
            expect(m.scrollHeight, 'page scrolls vertically').toBeLessThanOrEqual(m.innerHeight)
          }
          expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
          expect(onScreen(m.board, m.innerHeight), 'board on screen').toBe(true)
          if (m.hand) expect(onScreen(m.hand, m.innerHeight), 'hand on screen').toBe(true)
          if (width >= 1280) {
            expect(m.boardOverflow, 'board needs internal scroll').toBeLessThanOrEqual(1)
          }
        })
      }
    }
  }
})

// End of round and end of match summaries: the dialog stays inside the
// viewport with its headline and actions on screen (a long body scrolls
// inside the dialog, never the page), at every size and in Spanish.
const SUMMARIES: [game: string, scenario: string, dialog: string][] = [
  ['borderwatch', 'gameOver', 'match-summary'],
  ['centralyard', 'gameOver', 'match-summary'],
  ['centralyard', 'roundEnd', 'cy-round-summary'],
  ['rootaccess', 'gameOver', 'match-summary'],
  ['rootaccess', 'roundEnd', 'ra-round-summary'],
  ['containmentprotocol', 'victory', 'match-summary'],
  ['bureaucracy', 'gameOver', 'match-summary'],
  ['forgedprovenance', 'gameOver', 'match-summary'],
  ['tictactoe', 'gameOver', 'match-summary'],
]

for (const [game, scenario, dialog] of SUMMARIES) {
  for (const [width, height] of [[1280, 720], ...NARROW, [390, 844]] as const) {
    for (const lang of ['en', 'es']) {
      test(`${game} ${dialog} fits ${width}x${height} (${lang})`, async ({ page }) => {
        await page.setViewportSize({ width, height })
        // A round summary closes itself after a few seconds: wait for the
        // dialog, not for the whole page, whose countdown outlasts it.
        await open(page, game, scenario, 'dark', lang, SUITE_TILT, false)
        await page.getByTestId(dialog).waitFor()
        await waitForSettled(page, {
          selector: ['', '-title', '-body', '-actions']
            .map(part => `[data-testid="${dialog}${part}"]`)
            .join(', '),
          animations: false,
        })
        const m = await page.evaluate(id => {
          const box = (sel: string) => {
            const r = document.querySelector(sel)?.getBoundingClientRect()
            return r ? { top: r.top, bottom: r.bottom, left: r.left, right: r.right } : null
          }
          const body = document.querySelector<HTMLElement>(`[data-testid="${id}-body"]`)
          return {
            innerWidth: window.innerWidth,
            innerHeight: window.innerHeight,
            scrollHeight: document.documentElement.scrollHeight,
            scrollWidth: document.documentElement.scrollWidth,
            dialog: box(`[data-testid="${id}"]`),
            title: box(`[data-testid="${id}-title"]`),
            actions: box(`[data-testid="${id}-actions"]`),
            bodyOverflowX: body ? body.scrollWidth - body.clientWidth : 0,
          }
        }, dialog)
        const inside = (b: typeof m.dialog) =>
          b !== null &&
          b.top >= 0 &&
          b.left >= 0 &&
          b.bottom <= m.innerHeight + 1 &&
          b.right <= m.innerWidth + 1
        expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
        if (width >= 1280) {
          expect(m.scrollHeight, 'page scrolls vertically').toBeLessThanOrEqual(m.innerHeight)
        }
        expect(inside(m.dialog), 'dialog inside the viewport').toBe(true)
        expect(inside(m.title), 'headline on screen').toBe(true)
        expect(inside(m.actions), 'actions on screen').toBe(true)
        expect(m.bodyOverflowX, 'body scrolls sideways').toBeLessThanOrEqual(1)
      })
    }
  }
}

// GameTable objects (decks, discard) must stay on the felt and clear of the
// own hand at every desktop size, and on a short window too, also with large
// hand cards (a taller own seat leaves the felt less height). Borderwatch
// shows its order deck in this scenario, the tallest column of objects.
const TABLE_OBJECTS: [game: string, scenario: string, piles: number][] = [
  ['borderwatch', 'ordersTargeting', 3],
  ['centralyard', 'mid', 2],
  ['rootaccess', 'mid', 2],
  ['containmentprotocol', 'mid', 1],
  ['bureaucracy', 'start', 1],
]

for (const [game, scenario, piles] of TABLE_OBJECTS) {
  for (const handSize of ['medium', 'large']) {
    for (const [width, height] of [...DESKTOP, [1280, 600]] as const) {
      test(`${game} table objects stay on the felt at ${width}x${height}, ${handSize} hand`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height })
        await open(page, game, scenario)
        if (handSize !== 'medium') {
          await page.evaluate(
            v => document.documentElement.setAttribute('data-hand-size', v),
            handSize,
          )
          await waitForSettled(page)
        }
        const m = await page.evaluate(() => {
          const objects = document.querySelector('[data-testid="gt-objects"]')
          // The felt's padding box: piles must not spill onto the rail.
          const feltEl = objects?.parentElement
          const box = feltEl?.getBoundingClientRect()
          const rail = feltEl ? Number.parseFloat(getComputedStyle(feltEl).borderTopWidth) : 0
          const felt = box ? { top: box.top + rail, bottom: box.bottom - rail } : null
          // Each child of the game's objects wrapper is one pile with its caption.
          const items = [...(objects?.firstElementChild?.children ?? [])].map(el =>
            el.getBoundingClientRect(),
          )
          return {
            felt: felt ? { top: felt.top, bottom: felt.bottom } : null,
            top: Math.min(...items.map(r => r.top)),
            bottom: Math.max(...items.map(r => r.bottom)),
            count: items.length,
          }
        })
        expect(m.felt, 'felt').not.toBeNull()
        expect(m.count, 'piles on the felt').toBe(piles)
        expect(m.top, 'objects below the felt top').toBeGreaterThanOrEqual((m.felt?.top ?? 0) - 1)
        expect(m.bottom, 'objects above the felt bottom').toBeLessThanOrEqual(
          (m.felt?.bottom ?? 0) + 1,
        )
      })
    }
  }
}
