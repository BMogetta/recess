import { test } from '@playwright/test'

// Temporary probe for #740, not for merge.
for (let i = 0; i < 40; i++) {
  test(`probe centralyard hover ${i}`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'reduce' })
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.addInitScript(() => {
      const log: string[] = []
      ;(window as any).__log = log
      const t0 = performance.now()
      const desc = (el: Element | null) => {
        if (!el) return 'null'
        const slot = el.closest('[data-testid^="card-hand-slot-"]')
        if (slot) return slot.getAttribute('data-testid') as string
        return `${el.tagName}.${String(el.className).slice(0, 40)}#${el.getAttribute('data-testid') ?? ''}`
      }
      ;(window as any).__desc = desc
      for (const type of ['pointerover', 'pointerout', 'pointermove']) {
        document.addEventListener(
          type,
          e => {
            log.push(
              `${Math.round(performance.now() - t0)} ${type} ${desc(e.target as Element)} ${(e as PointerEvent).clientX},${(e as PointerEvent).clientY}`,
            )
          },
          true,
        )
      }
      new MutationObserver(ms => {
        for (const m of ms) {
          if (m.type === 'childList') {
            for (const n of [...m.addedNodes, ...m.removedNodes]) {
              if (
                n instanceof Element &&
                (n.matches('[data-testid^="card-hand-slot-"]') ||
                  n.querySelector?.('[data-testid^="card-hand-slot-"]'))
              )
                log.push(
                  `${Math.round(performance.now() - t0)} ${m.addedNodes.length ? 'add' : 'remove'} ${desc(n)}`,
                )
            }
          } else if (m.attributeName === 'data-inspected') {
            log.push(
              `${Math.round(performance.now() - t0)} inspected ${(m.target as Element).getAttribute('data-testid')} ${(m.target as Element).hasAttribute('data-inspected')}`,
            )
          }
        }
      }).observe(document, {
        subtree: true,
        childList: true,
        attributes: true,
        attributeFilter: ['data-inspected'],
      })
      window.addEventListener('resize', () =>
        log.push(`${Math.round(performance.now() - t0)} resize ${innerWidth}x${innerHeight}`),
      )
      matchMedia('(prefers-reduced-motion: reduce)').addEventListener('change', e =>
        log.push(`${Math.round(performance.now() - t0)} rm ${e.matches}`),
      )
      log.push(`0 rm-initial ${matchMedia('(prefers-reduced-motion: reduce)').matches}`)
    })
    await page.goto(`/dev/games?game=centralyard&scenario=mid&theme=dark&lang=en&frame=app`)
    await page.getByTestId('card-hand-slot-0').waitFor()
    await page.waitForTimeout(400)
    const pose = page.getByTestId('card-hand-slot-0').locator('[data-card-pose]')
    const geo = () =>
      page.evaluate(() => {
        const r = (sel: string) => {
          const el = document.querySelector(sel)
          if (!el) return 'none'
          const b = el.getBoundingClientRect()
          return `${b.left.toFixed(1)},${b.top.toFixed(1)} ${b.width.toFixed(1)}x${b.height.toFixed(1)}`
        }
        return [
          `pose0 ${r('[data-testid="card-hand-slot-0"] [data-card-pose]')}`,
          `slot0 ${r('[data-testid="card-hand-slot-0"]')}`,
          `slot1 ${r('[data-testid="card-hand-slot-1"]')}`,
          `hand ${r('[data-testid="card-hand"]')}`,
          `slots ${document.querySelectorAll('[data-testid^="card-hand-slot-"]').length}`,
          `inspected ${document.querySelector('[data-testid="card-hand-slot-0"]')?.hasAttribute('data-inspected')}`,
        ].join(' | ')
      })
    const before = await geo()
    const w0 = await pose.evaluate(el => el.getBoundingClientRect().width)
    await page.evaluate(() => (window as any).__log.push('--- hover start'))
    await pose.hover()
    await page.evaluate(() => (window as any).__log.push('--- hover done'))
    await page.waitForTimeout(60)
    const w1 = await pose.evaluate(el => el.getBoundingClientRect().width)
    const after = await geo()
    const stack = await page.evaluate(() => {
      const log = (window as any).__log as string[]
      const m = [...log].reverse().find(l => l.includes('pointerover'))
      const xy = m?.split(' ').pop()?.split(',').map(Number) ?? [0, 0]
      return document
        .elementsFromPoint(xy[0], xy[1])
        .slice(0, 6)
        .map(el => (window as any).__desc(el))
        .join(' > ')
    })
    await page.waitForTimeout(500)
    const w2 = await pose.evaluate(el => el.getBoundingClientRect().width)
    const log = await page.evaluate(() => (window as any).__log as string[])
    const ok = w1 / w0 >= 1.2
    console.log(
      `PROBE ${i} ${ok ? 'PASS' : 'FAIL'} ratio60=${(w1 / w0).toFixed(3)} ratio560=${(w2 / w0).toFixed(3)}\n  before ${before}\n  after  ${after}\n  stack  ${stack}${ok ? '' : `\n${log.filter(l => !l.includes('pointermove')).join('\n')}\n moves:${log.filter(l => l.includes('pointermove')).length}`}`,
    )
  })
}
