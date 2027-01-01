import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// The floating Friends button sits fixed at the bottom-left corner. Every
// signed-in page ends above a strip the app shell reserves for it, so at the
// end of the page's scroll no interactive element or text sits under the
// button. With the friends entry in the header nothing is reserved. The room
// has its own spec (room.spec.ts) for its inner scroll; the game table is out
// of scope. Runs against the dev page preview, which renders the pages from
// fixtures.

const SIZES = [
  [1280, 800],
  [1024, 768],
  [768, 1024],
  [640, 800],
  [390, 844],
] as const

const PAGES = ['lobby', 'profile', 'admin'] as const

async function open(page: Page, name: string) {
  await page.goto(`/dev/preview?page=${name}&theme=dark&lang=en`)
  await page.getByTestId('friends-btn').waitFor()
  await waitForSettled(page)
}

async function scrollToEnd(page: Page) {
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  await waitForSettled(page)
}

/**
 * Descriptions of the interactive elements and text under the Friends button
 * right now. Text is measured per text node, so a wide block whose text ends
 * before the button does not count.
 */
async function underButton(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const btn = document.querySelector('[data-testid="friends-btn"]')!
    const b = btn.getBoundingClientRect()
    const hits = (r: DOMRect) =>
      r.width > 0 &&
      r.height > 0 &&
      r.left < b.right &&
      r.right > b.left &&
      r.top < b.bottom &&
      r.bottom > b.top
    const found: string[] = []
    const interactive = 'a[href],button,input,select,textarea,[role="button"],[tabindex="0"]'
    for (const el of document.querySelectorAll(interactive)) {
      if (btn.contains(el)) continue
      if (hits(el.getBoundingClientRect())) {
        found.push(`${el.tagName.toLowerCase()} ${el.getAttribute('data-testid') ?? ''}`.trim())
      }
    }
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT)
    const range = document.createRange()
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const text = n.textContent?.trim()
      const parent = n.parentElement
      if (!text || !parent || btn.contains(parent)) continue
      if (['SCRIPT', 'STYLE', 'NOSCRIPT'].includes(parent.tagName)) continue
      if (getComputedStyle(parent).visibility === 'hidden') continue
      range.selectNodeContents(n)
      if ([...range.getClientRects()].some(hits)) found.push(`text "${text.slice(0, 30)}"`)
    }
    return found
  })
}

for (const name of PAGES) {
  test.describe(`${name} page`, () => {
    for (const [width, height] of SIZES) {
      test(`the Friends button covers nothing at the end of the scroll at ${width}x${height}`, async ({
        page,
      }) => {
        await page.setViewportSize({ width, height })
        await open(page, name)
        await scrollToEnd(page)
        expect(await underButton(page)).toEqual([])
      })
    }

    test('nothing is reserved with the friends entry in the header', async ({ page }) => {
      await page.setViewportSize({ width: 1280, height: 800 })
      await open(page, name)
      const reserved = () =>
        page.evaluate(() =>
          Number.parseFloat(getComputedStyle(document.querySelector('.app-main')!).paddingBottom),
        )
      expect(await reserved(), 'strip with the floating button').toBeGreaterThan(20)
      await page.evaluate(() =>
        document.documentElement.setAttribute('data-friends-entry', 'header'),
      )
      await waitForSettled(page)
      expect(await reserved(), 'strip with the header entry').toBe(0)
    })
  })
}
