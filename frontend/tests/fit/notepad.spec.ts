import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// The private notepad, docked, takes layout space beside the page (a column
// on wide screens, a strip above it on narrow ones), so opening it on the
// game screen must shrink the table instead of covering the board or the own
// hand, and the page still must not scroll. Floating, it leaves the layout
// alone and stays inside the viewport.

const GAMES: Record<string, string> = {
  borderwatch: 'mid',
  rootaccess: 'mid',
  centralyard: 'mid',
  containmentprotocol: 'mid',
  bureaucracy: 'mid',
  forgedprovenance: 'mid',
  tictactoe: 'mid',
}

const SIZES = [
  [1280, 720],
  [1920, 1080],
  [1024, 768],
  [768, 1024],
  [640, 960],
  [390, 844],
] as const

interface Rect {
  left: number
  top: number
  right: number
  bottom: number
  height: number
}

async function measure(page: Page) {
  return page.evaluate(() => {
    const rect = (sel: string): Rect | null => {
      const el = document.querySelector(sel)
      if (!el) return null
      const r = el.getBoundingClientRect()
      return { left: r.left, top: r.top, right: r.right, bottom: r.bottom, height: r.height }
    }
    const board = document.querySelector<HTMLElement>('[data-testid="gv-board"]')
    return {
      boardOverflow: board ? board.scrollHeight - board.clientHeight : 0,
      scrollHeight: document.documentElement.scrollHeight,
      scrollWidth: document.documentElement.scrollWidth,
      innerHeight: window.innerHeight,
      innerWidth: window.innerWidth,
      notepad: rect('[data-testid="notepad"]'),
      field: rect('[data-testid="notepad-text"]'),
      board: rect('[data-testid="gv-board"]'),
      hand: rect('[data-testid="gv-hand"]'),
    }
  })
}

function overlaps(a: Rect, b: Rect) {
  // One pixel of tolerance for subpixel borders.
  return (
    a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1
  )
}

function onScreen(r: Rect | null, innerHeight: number) {
  return r !== null && r.height > 0 && r.top >= 0 && r.bottom <= innerHeight + 1
}

for (const [game, scenario] of Object.entries(GAMES)) {
  for (const [width, height] of SIZES) {
    test(`${game} notepad leaves board and hand clear at ${width}x${height}`, async ({ page }) => {
      await page.setViewportSize({ width, height })
      await page.goto(`/dev/games?game=${game}&scenario=${scenario}&theme=dark`)
      await page.getByTestId('gv-board').waitFor()
      await page.getByTestId('notepad-btn').click()
      await page.getByTestId('notepad').waitFor()
      await waitForSettled(page)
      const m = await measure(page)
      expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
      if (width >= 1024) {
        expect(m.scrollHeight, 'page scrolls vertically').toBeLessThanOrEqual(m.innerHeight)
        expect(m.boardOverflow, 'board needs internal scroll').toBeLessThanOrEqual(1)
      }
      expect(m.notepad && m.board).toBeTruthy()
      if (!m.notepad || !m.board) return
      expect(onScreen(m.notepad, m.innerHeight), 'notepad on screen').toBe(true)
      expect(m.field?.height ?? 0, 'room to write').toBeGreaterThanOrEqual(40)
      expect(overlaps(m.notepad, m.board), 'notepad covers the board').toBe(false)
      expect(onScreen(m.board, m.innerHeight), 'board on screen').toBe(true)
      if (m.hand) {
        expect(overlaps(m.notepad, m.hand), 'notepad covers the hand').toBe(false)
        expect(onScreen(m.hand, m.innerHeight), 'hand on screen').toBe(true)
      }
    })
  }
}

test('floating notepad leaves the layout alone and stays inside the viewport', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.goto('/dev/games?game=rootaccess&scenario=mid&theme=dark')
  await page.getByTestId('gv-board').waitFor()
  await waitForSettled(page)
  const before = (await measure(page)).board
  await page.getByTestId('notepad-btn').click()
  await page.getByTestId('notepad-mode').click()
  await expect(page.getByTestId('notepad')).toHaveAttribute('data-mode', 'floating')
  await waitForSettled(page)
  const m = await measure(page)
  expect(m.board, 'the board keeps its box').toEqual(before)
  expect(m.notepad && onScreen(m.notepad, m.innerHeight)).toBe(true)
  expect(m.notepad?.right ?? 0).toBeLessThanOrEqual(m.innerWidth)

  // Dragged past the edge, then the window shrinks: it stays inside.
  const head = page.getByTestId('notepad-head')
  const box = await head.boundingBox()
  if (!box) throw new Error('no notepad head')
  await page.mouse.move(box.x + 60, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + 2000, box.y + 2000, { steps: 6 })
  await page.mouse.up()
  await page.setViewportSize({ width: 800, height: 600 })
  await waitForSettled(page)
  const after = await measure(page)
  expect(after.notepad?.left ?? -1).toBeGreaterThanOrEqual(0)
  expect(after.notepad?.right ?? 9999).toBeLessThanOrEqual(after.innerWidth)
  expect(after.notepad?.bottom ?? 9999).toBeLessThanOrEqual(after.innerHeight)
})

for (const [width, height] of [
  [1280, 800],
  [768, 1024],
  [390, 844],
] as const) {
  test(`docked notepad takes layout space on the lobby at ${width}x${height}`, async ({ page }) => {
    await page.setViewportSize({ width, height })
    await page.goto('/dev/preview?page=lobby&theme=dark&lang=en')
    await page.getByTestId('leaderboard-table').waitFor()
    await page.getByTestId('notepad-btn').click()
    await page.getByTestId('notepad').waitFor()
    await waitForSettled(page)
    const m = await page.evaluate(() => {
      const r = (sel: string) => {
        const el = document.querySelector(sel)
        if (!el) return null
        const b = el.getBoundingClientRect()
        return { left: b.left, top: b.top, right: b.right, bottom: b.bottom, height: b.height }
      }
      return {
        notepad: r('[data-testid="notepad"]'),
        main: r('.app-main'),
        header: r('header'),
        scrollWidth: document.documentElement.scrollWidth,
        innerWidth: window.innerWidth,
        innerHeight: window.innerHeight,
      }
    })
    expect(m.scrollWidth, 'page scrolls horizontally').toBeLessThanOrEqual(m.innerWidth)
    expect(m.notepad && m.main && m.header).toBeTruthy()
    if (!m.notepad || !m.main || !m.header) return
    expect(overlaps(m.notepad, m.main), 'notepad covers the page').toBe(false)
    expect(m.notepad.top, 'notepad below the navbar').toBeGreaterThanOrEqual(m.header.bottom - 1)
    expect(onScreen(m.notepad, m.innerHeight), 'notepad on screen').toBe(true)
  })
}
