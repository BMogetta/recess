import { expect, type Page, test } from '@playwright/test'
import { waitForSettled } from './settle'

// Card text is never truncated: every card of every card game, at every size
// the app shows cards (the card galleries of the dev preview), must show all
// of its text. A text block fails when its content overflows its box (on any
// side, compared by rendered boxes as well as scroll sizes), when an ancestor
// clips it (overflow or clip-path), when it is hidden, or when a line clamp
// or ellipsis applies. Runs in every skin and language, at desktop and phone
// widths, and with the widest font preference (OpenDyslexic). SVG text is
// not checked: it scales with its drawing. FitText shrinks text to fit, so a failure
// means a face needs a bigger box or a FitText.

const GALLERIES = ['rootaccess', 'borderwatch', 'centralyard', 'containmentprotocol', 'bureaucracy']
const THEMES = ['dark', 'light', 'slate', 'ivory']
const LANGS = ['en', 'es']

interface Failure {
  game: string
  card: string
  width: string
  text: string
  problem: string
}

// A string that only appears once the language took effect.
const LANG_PROBE: Record<string, string> = { en: 'Heavy Infantry', es: 'Infantería pesada' }

async function openGallery(page: Page, theme: string, lang: string, font?: string) {
  await page.goto(`/dev/games?game=gallery&theme=${theme}&lang=${lang}`)
  for (const id of GALLERIES) await page.getByTestId(`card-gallery-${id}`).waitFor()
  await expect(page.getByTestId('card-gallery-borderwatch')).toContainText(LANG_PROBE[lang])
  if (font) {
    await page.evaluate(f => document.documentElement.setAttribute('data-font', f), font)
  }
  // FitText refits on font load and resize; wait until every text holds
  // its size. The galleries hold thousands of texts, and a font swap refits
  // them all, which takes a loaded CI runner well over the default timeout.
  await waitForSettled(page, { selector: '[data-fit-text] > span', timeout: 60_000 })
}

function findTextProblems(page: Page): Promise<{ checked: number; failures: Failure[] }> {
  return page.evaluate(() => {
    const TOL = 1
    const failures: Failure[] = []
    let checked = 0
    const clips = (el: Element) => {
      const s = getComputedStyle(el)
      return s.overflowX !== 'visible' || s.overflowY !== 'visible' || s.clipPath !== 'none'
    }
    const isBox = (el: Element) => !getComputedStyle(el).display.startsWith('inline')

    for (const figure of document.querySelectorAll<HTMLElement>('figure[data-gallery-card]')) {
      const gallery = figure.closest<HTMLElement>('[data-testid^="card-gallery-"]')
      const where = {
        game: gallery?.dataset.testid?.replace('card-gallery-', '') ?? '?',
        card: figure.dataset.galleryCard ?? '?',
        width: figure.dataset.galleryWidth ?? '?',
      }
      for (const face of figure.querySelectorAll<HTMLElement>('[data-card-face]')) {
        const walker = document.createTreeWalker(face, NodeFilter.SHOW_TEXT)
        for (let node = walker.nextNode(); node; node = walker.nextNode()) {
          const text = node.textContent?.trim() ?? ''
          const parent = node.parentElement
          if (!text || !parent) continue
          // SVG text scales with its drawing; screen-reader-only text is
          // hidden on purpose.
          if (parent.closest('svg') || parent.closest('[data-card-sr]')) continue
          checked++
          const fail = (problem: string) => failures.push({ ...where, text, problem })

          const range = document.createRange()
          range.selectNodeContents(node)
          const rects = [...range.getClientRects()].filter(r => r.width > 0 && r.height > 0)
          if (rects.length === 0 || getComputedStyle(parent).visibility !== 'visible') {
            fail('hidden')
            continue
          }

          // Inside a FitText, the text block must stay in the box on every
          // side (a centred or end-aligned block that grew wider than its
          // box spills past the start edge, which scroll sizes miss). Line
          // boxes, not glyph rects, so the font's ascent padding does not
          // count.
          const fitBox = parent.closest<HTMLElement>('[data-fit-text]')
          const block = fitBox?.firstElementChild
          if (fitBox && block) {
            const own = fitBox.getBoundingClientRect()
            const r = block.getBoundingClientRect()
            if (
              r.left < own.left - TOL ||
              r.right > own.right + TOL ||
              r.top < own.top - TOL ||
              r.bottom > own.bottom + TOL
            ) {
              fail('spills out of its box')
            }
          }

          for (let el: Element | null = parent; el && el !== figure; el = el.parentElement) {
            const s = getComputedStyle(el)
            if (s.webkitLineClamp !== 'none' && s.webkitLineClamp !== '') {
              fail(`line clamp on <${el.tagName.toLowerCase()} class="${el.className}">`)
            }
            if (s.textOverflow === 'ellipsis' && s.overflowX !== 'visible') {
              fail(`ellipsis on <${el.tagName.toLowerCase()} class="${el.className}">`)
            }
            if (isBox(el) && el instanceof HTMLElement) {
              if (
                el.scrollHeight > el.clientHeight + TOL ||
                el.scrollWidth > el.clientWidth + TOL
              ) {
                // Only boxes that hold text in flow count; the face root may
                // have decorative layers past its edge.
                if (el === parent || el.hasAttribute('data-fit-text')) {
                  fail(
                    `overflows its box (${el.scrollWidth}x${el.scrollHeight} in ${el.clientWidth}x${el.clientHeight})`,
                  )
                }
              }
            }
            if (clips(el)) {
              const box = el.getBoundingClientRect()
              const out = rects.some(
                r =>
                  r.left < box.left - TOL ||
                  r.right > box.right + TOL ||
                  r.top < box.top - TOL ||
                  r.bottom > box.bottom + TOL,
              )
              if (out) fail(`clipped by <${el.tagName.toLowerCase()} class="${el.className}">`)
            }
          }
        }
        for (const box of face.querySelectorAll<HTMLElement>('[data-fit="overflow"]')) {
          const inner = box.firstElementChild as HTMLElement
          const b = box.getBoundingClientRect()
          const i = inner.getBoundingClientRect()
          failures.push({
            ...where,
            text: box.textContent ?? '',
            problem: `FitText at its minimum still overflows (box ${box.clientWidth}x${box.clientHeight} scroll ${box.scrollWidth}x${box.scrollHeight}, text at ${inner.offsetLeft},${inner.offsetTop} ${inner.offsetWidth}x${inner.offsetHeight}, edges ${[i.left - b.left, i.top - b.top, b.right - i.right, b.bottom - i.bottom].map(v => v.toFixed(2)).join('/')})`,
          })
        }
      }
    }
    return { checked, failures }
  })
}

/** One line per game, problem and text, with the card widths it hits. */
function summarize(failures: Failure[]): string[] {
  const groups = new Map<string, Set<string>>()
  for (const f of failures) {
    const key = `${f.game} "${f.text}" ${process.env.CARD_TEXT_DETAIL ? f.problem : f.problem.replace(/\(.*\)/, '').trim()}`
    const set = groups.get(key) ?? new Set<string>()
    set.add(`${f.card}@${f.width}`)
    groups.set(key, set)
  }
  return [...groups].map(([key, at]) => {
    const list = [...at]
    return `${key}: ${list.slice(0, 6).join(', ')}${list.length > 6 ? ` and ${list.length - 6} more` : ''}`
  })
}

for (const theme of THEMES) {
  for (const lang of LANGS) {
    test(`every card shows its full text, ${theme}, ${lang}`, async ({ page }) => {
      test.setTimeout(90_000)
      await page.setViewportSize({ width: 1280, height: 720 })
      await openGallery(page, theme, lang)
      const { checked, failures } = await findTextProblems(page)
      expect(checked, 'text blocks checked').toBeGreaterThan(1000)
      expect(summarize(failures)).toEqual([])
    })
  }
}

// Phone width: the theme's font scale drops; check nothing hides text at
// small screens.
for (const theme of THEMES) {
  for (const lang of LANGS) {
    test(`every card shows its full text at phone width, ${theme}, ${lang}`, async ({ page }) => {
      test.setTimeout(90_000)
      await page.setViewportSize({ width: 390, height: 844 })
      await openGallery(page, theme, lang)
      const { failures } = await findTextProblems(page)
      expect(summarize(failures)).toEqual([])
    })
  }
}

// The widest font preference also replaces the display face.
for (const lang of LANGS) {
  test(`every card shows its full text with OpenDyslexic, ${lang}`, async ({ page }) => {
    test.setTimeout(90_000)
    await page.setViewportSize({ width: 1280, height: 720 })
    await openGallery(page, 'dark', lang, 'opendyslexic')
    const { failures } = await findTextProblems(page)
    expect(summarize(failures)).toEqual([])
  })
}
