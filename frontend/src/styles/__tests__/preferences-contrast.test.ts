import { describe, expect, it } from 'vitest'
import { Accent, ColorVision } from '@/lib/preferences'
import { hasRule, type Prefs, prefColor, tokenValue } from './preferenceTokens'
import { contrast, over, type RGBA, THEMES } from './themeTokens'

// Every preference that touches colour must keep WCAG AA in every theme:
// 4.5:1 for text, 3:1 for the focus ring and for borders (non-text
// contrast). These read the palettes from the CSS, so a token edit that
// breaks contrast fails here.

const SURFACES = [
  '--color-bg-base',
  '--color-bg-surface',
  '--color-bg-elevated',
  '--color-bg-hover',
]
const TEXT_TOKENS = [
  '--color-text-primary',
  '--color-text-secondary',
  '--color-text-muted',
  '--color-interactive',
  '--color-interactive-muted',
  '--color-danger',
  '--color-success',
  '--color-warning',
]
const ACCENTS = Object.values(Accent)

function accentPrefs(accent: string): Prefs {
  return accent === Accent.Default ? {} : { accent }
}

function minOnSurfaces(theme: string, token: string, prefs: Prefs): number {
  const fg = prefColor(theme, token, prefs)
  return Math.min(...SURFACES.map(s => contrast(fg, prefColor(theme, s, prefs))))
}

/** Contrast of a translucent ring or border against the surface it sits on. */
function minOverlayOnSurfaces(theme: string, token: string, prefs: Prefs): number {
  const top = prefColor(theme, token, prefs)
  return Math.min(
    ...SURFACES.map(s => {
      const base = prefColor(theme, s, prefs)
      return contrast(over(top, base), base)
    }),
  )
}

describe('accent colours', () => {
  for (const theme of Object.keys(THEMES)) {
    for (const accent of ACCENTS) {
      for (const highContrast of [false, true]) {
        const prefs: Prefs = {
          ...accentPrefs(accent),
          ...(highContrast ? { contrast: 'high' } : {}),
        }
        const label = `${theme} / ${accent}${highContrast ? ' / high contrast' : ''}`

        it(`${label}: accent text reads on every surface (>= 4.5:1)`, () => {
          for (const token of ['--color-interactive', '--color-interactive-muted']) {
            expect(minOnSurfaces(theme, token, prefs), token).toBeGreaterThanOrEqual(4.5)
          }
        })

        it(`${label}: page background reads on the accent fills (>= 4.5:1)`, () => {
          const base = prefColor(theme, '--color-bg-base', prefs)
          for (const fill of ['--color-interactive', '--color-interactive-hover']) {
            expect(contrast(base, prefColor(theme, fill, prefs)), fill).toBeGreaterThanOrEqual(4.5)
          }
        })

        it(`${label}: the focus ring stands out from every surface (>= 3:1)`, () => {
          expect(minOverlayOnSurfaces(theme, '--color-focus-ring', prefs)).toBeGreaterThanOrEqual(3)
        })
      }
    }
  }

  it('defines every accent for every theme', () => {
    for (const theme of ['dark', 'light', 'slate', 'ivory']) {
      for (const accent of ACCENTS.filter(a => a !== Accent.Default)) {
        expect(hasRule({ theme, accent }), `${theme} / ${accent}`).toBe(true)
      }
    }
  })
})

describe('high contrast', () => {
  const prefs: Prefs = { contrast: 'high' }
  for (const theme of Object.keys(THEMES)) {
    it(`${theme}: every text token still reads on every surface (>= 4.5:1)`, () => {
      for (const token of TEXT_TOKENS) {
        expect(minOnSurfaces(theme, token, prefs), token).toBeGreaterThanOrEqual(4.5)
      }
    })

    it(`${theme}: secondary and muted text are stronger (>= 7:1)`, () => {
      for (const token of ['--color-text-secondary', '--color-text-muted']) {
        expect(minOnSurfaces(theme, token, prefs), token).toBeGreaterThanOrEqual(7)
      }
    })

    it(`${theme}: borders are opaque and reach 3:1 on every surface`, () => {
      for (const token of ['--color-border', '--color-border-bright', '--color-card-border']) {
        expect(prefColor(theme, token, prefs)[3], `${token} alpha`).toBe(1)
        expect(minOnSurfaces(theme, token, prefs), token).toBeGreaterThanOrEqual(3)
      }
    })

    it(`${theme}: no translucent backdrop or grain`, () => {
      expect(prefColor(theme, '--color-bg-overlay', prefs)[3]).toBe(1)
      expect(tokenValue(theme, '--noise-opacity', prefs)).toBe('0')
    })

    it(`${theme}: high contrast also wins over an accent's tinted borders`, () => {
      const withAccent = prefColor(theme, '--color-border', { ...prefs, accent: Accent.Teal })
      expect(withAccent).toEqual(prefColor(theme, '--color-border', prefs))
    })
  }
})

// --- Game table ------------------------------------------------------------

// GameTable paints the room around the table and the felt under the board,
// both off the surface tokens. Seat plates sit on the room and status text,
// captions and labels on the felt, so every text token must read on each,
// including where they are darkest or lightest: under the full vignette at
// the room's edge, the shaded felt edge and the centre of the pool of light.
// Not modelled: the band right under the felt where the table's drop shadow
// falls, which is no place for bare text (docs/adding-a-game.md).
const STRONG_IN_HIGH_CONTRAST = ['--color-text-secondary', '--color-text-muted']

function tableGrounds(theme: string, prefs: Prefs): Record<string, RGBA> {
  const room = prefColor(theme, '--color-room', prefs)
  const felt = prefColor(theme, '--color-felt', prefs)
  return {
    room,
    'room under the vignette': over(prefColor(theme, '--color-room-edge', prefs), room),
    felt,
    'shaded felt edge': over(prefColor(theme, '--color-felt-edge', prefs), felt),
    'felt under the light': over(prefColor(theme, '--color-table-light', prefs), felt),
  }
}

describe('game table room and felt', () => {
  for (const theme of Object.keys(THEMES)) {
    for (const highContrast of [false, true]) {
      const prefs: Prefs = highContrast ? { contrast: 'high' } : {}
      const label = `${theme}${highContrast ? ' / high contrast' : ''}`

      it(`${label}: every text token reads on the room and the felt (>= 4.5:1)`, () => {
        for (const [ground, bg] of Object.entries(tableGrounds(theme, prefs))) {
          for (const token of TEXT_TOKENS) {
            // High contrast holds secondary and muted text to 7:1 here too.
            const min = highContrast && STRONG_IN_HIGH_CONTRAST.includes(token) ? 7 : 4.5
            expect(
              contrast(prefColor(theme, token, prefs), bg),
              `${token} on ${ground}`,
            ).toBeGreaterThanOrEqual(min)
          }
        }
      })
    }

    it(`${theme}: accent text reads on the room and the felt (>= 4.5:1)`, () => {
      for (const accent of ACCENTS) {
        const prefs = accentPrefs(accent)
        for (const [ground, bg] of Object.entries(tableGrounds(theme, prefs))) {
          for (const token of ['--color-interactive', '--color-interactive-muted']) {
            expect(
              contrast(prefColor(theme, token, prefs), bg),
              `${accent} ${token} on ${ground}`,
            ).toBeGreaterThanOrEqual(4.5)
          }
        }
      }
    })

    it(`${theme}: high contrast drops the vignette, edge shade and light`, () => {
      for (const token of ['--color-room-edge', '--color-felt-edge', '--color-table-light']) {
        expect(prefColor(theme, token, { contrast: 'high' })[3], token).toBe(0)
      }
    })
  }
})

// --- Table materials and card figure/ground ----------------------------------

// A game material (GameTable `material`) must stay quieter than the cards on
// it: its drawn lines (ink always darker than the paper, as on a real map)
// are capped against its own paper, and the card faces keep a step of
// luminance from the open paper and the pool of light, where the board sits.
// Text must read on every part of it: paper, lines, light and the shaded
// edge. Every table card also gets a rim that stands out from every surface
// under it, plain felt included. The rim alone defines the card where the
// face and the ground sit near 1:1: plain felt, the shaded edge of the felt
// or material (dark themes) and board wells (a game's darker slot fill, here
// Borderwatch's `.well`: --color-bg-base at 30% in Board.module.css). High
// contrast shows plain felt (GameTable.module.css) and uses the opaque card
// border as rim. Layers compose as GameTable paints them, top first: light,
// edge shade, the material's lines, the paper. Not modelled: card shadows,
// whose blurred peak is not a token, and the rim's width inside a scaled
// BoardStage.
const MATERIAL_LIGHT = '--color-material-light'
const MATERIAL_EDGE = '--color-material-edge'
const TABLE_MATERIALS = [
  ['Borderwatch frontier map', 'map'],
  ['Central Yard concrete', 'yard'],
  ['Containment Protocol blueprint', 'blueprint'],
  ['Bureaucracy city ledger', 'ledger'],
  ['Root Access circuit board', 'circuit'],
  ['Tic-Tac-Toe squared paper', 'squared'],
].map(([name, key]) => ({
  name,
  paper: `--color-${key}-paper`,
  ink: `--color-${key}-ink`,
  light: MATERIAL_LIGHT,
  edge: MATERIAL_EDGE,
}))
/** Most a single drawn line may stand out from the paper under it. */
const MATERIAL_LINE_MAX = 1.15
/** Most two crossing lines may stand out from the paper. */
const MATERIAL_CROSSING_MAX = 1.3
/** Least a card face (face or its shaded edge) differs from the material. */
const CARD_ON_MATERIAL_MIN = 1.1
/** Least the card rim stands out from any table surface. */
const CARD_RIM_MIN = 2
const CARD_FACES = ['--color-card-face', '--color-card-face-edge']
/** Alpha of Borderwatch's board well fill (Board.module.css `.well`). */
const WELL_ALPHA = 0.3

type Material = (typeof TABLE_MATERIALS)[number]

/** Open paper and the pool of light over it: where the board lies. */
function openMaterial(theme: string, m: Material, prefs: Prefs = {}): Record<string, RGBA> {
  const paper = prefColor(theme, m.paper, prefs)
  return {
    paper,
    'paper under the light': over(prefColor(theme, m.light, prefs), paper),
  }
}

/** Every part of the material text can sit on. */
function materialGrounds(theme: string, m: Material, prefs: Prefs = {}): Record<string, RGBA> {
  const paper = prefColor(theme, m.paper, prefs)
  const ink = prefColor(theme, m.ink, prefs)
  const light = prefColor(theme, m.light, prefs)
  const edge = prefColor(theme, m.edge, prefs)
  const line = over(ink, paper)
  return {
    ...openMaterial(theme, m, prefs),
    'a line on the paper': line,
    'a line under the light': over(light, line),
    'shaded edge': over(edge, paper),
    'a line under the shaded edge': over(edge, line),
  }
}

function well(theme: string, bg: RGBA): RGBA {
  const [r, g, b] = prefColor(theme, '--color-bg-base')
  return over([r, g, b, WELL_ALPHA], bg)
}

describe('table materials and card figure/ground', () => {
  for (const theme of Object.keys(THEMES)) {
    for (const m of TABLE_MATERIALS) {
      const label = `${theme} / ${m.name}`

      it(`${label}: the paper is opaque`, () => {
        expect(prefColor(theme, m.paper)[3]).toBe(1)
      })

      it(`${label}: lines stay quiet on the paper (<= ${MATERIAL_LINE_MAX}:1)`, () => {
        const ink = prefColor(theme, m.ink)
        const light = prefColor(theme, m.light)
        const paper = prefColor(theme, m.paper)
        const line = over(ink, paper)
        expect(contrast(line, paper), 'line on the paper').toBeLessThanOrEqual(MATERIAL_LINE_MAX)
        expect(
          contrast(over(light, line), over(light, paper)),
          'line under the light',
        ).toBeLessThanOrEqual(MATERIAL_LINE_MAX)
        expect(contrast(over(ink, line), paper), 'crossing lines').toBeLessThanOrEqual(
          MATERIAL_CROSSING_MAX,
        )
      })

      it(`${label}: card faces stand apart from the open material (>= ${CARD_ON_MATERIAL_MIN}:1)`, () => {
        for (const [ground, bg] of Object.entries(openMaterial(theme, m))) {
          for (const face of CARD_FACES) {
            expect(
              contrast(prefColor(theme, face), bg),
              `${face} on ${ground}`,
            ).toBeGreaterThanOrEqual(CARD_ON_MATERIAL_MIN)
          }
        }
      })

      it(`${label}: every text token reads on the material (>= 4.5:1)`, () => {
        for (const [ground, bg] of Object.entries(materialGrounds(theme, m))) {
          for (const token of TEXT_TOKENS) {
            expect(
              contrast(prefColor(theme, token), bg),
              `${token} on ${ground}`,
            ).toBeGreaterThanOrEqual(4.5)
          }
        }
        for (const accent of ACCENTS) {
          const prefs = accentPrefs(accent)
          for (const [ground, bg] of Object.entries(materialGrounds(theme, m, prefs))) {
            for (const token of ['--color-interactive', '--color-interactive-muted']) {
              expect(
                contrast(prefColor(theme, token, prefs), bg),
                `${accent} ${token} on ${ground}`,
              ).toBeGreaterThanOrEqual(4.5)
            }
          }
        }
      })
    }

    it(`${theme}: the card rim stands out from every table surface (>= ${CARD_RIM_MIN}:1)`, () => {
      const rim = prefColor(theme, '--color-card-rim')
      const grounds: Record<string, RGBA> = { ...tableGrounds(theme, {}) }
      for (const m of TABLE_MATERIALS) {
        for (const [name, bg] of Object.entries(materialGrounds(theme, m))) {
          grounds[`${m.name}: ${name}`] = bg
        }
      }
      for (const [name, bg] of Object.entries({ ...grounds })) {
        if (!name.startsWith('room')) grounds[`board well on ${name}`] = well(theme, bg)
      }
      for (const [ground, bg] of Object.entries(grounds)) {
        expect(contrast(over(rim, bg), bg), `rim on ${ground}`).toBeGreaterThanOrEqual(CARD_RIM_MIN)
      }
    })

    it(`${theme}: high contrast uses an opaque rim that reaches 3:1 on the felt`, () => {
      const prefs: Prefs = { contrast: 'high' }
      const rim = prefColor(theme, '--color-card-rim', prefs)
      expect(rim[3]).toBe(1)
      for (const [ground, bg] of Object.entries(tableGrounds(theme, prefs))) {
        if (ground.startsWith('room')) continue
        expect(contrast(rim, bg), `rim on ${ground}`).toBeGreaterThanOrEqual(3)
        expect(
          contrast(rim, well(theme, bg)),
          `rim on a board well on ${ground}`,
        ).toBeGreaterThanOrEqual(3)
      }
    })
  }
})

// --- Colour vision ---------------------------------------------------------

// Machado, Oliveira and Fernandes (2009), severity 1.0, applied to linear RGB.
const CVD: Record<string, number[][]> = {
  protanopia: [
    [0.152_286, 1.052_583, -0.204_868],
    [0.114_503, 0.786_281, 0.099_216],
    [-0.003_882, -0.048_116, 1.051_998],
  ],
  deuteranopia: [
    [0.367_322, 0.860_646, -0.227_968],
    [0.280_085, 0.672_501, 0.047_413],
    [-0.011_82, 0.042_94, 0.968_881],
  ],
  tritanopia: [
    [1.255_528, -0.076_749, -0.178_779],
    [-0.078_411, 0.930_809, 0.147_602],
    [0.004_733, 0.691_367, 0.3039],
  ],
}

const toLinear = (c: number) => {
  const s = c / 255
  return s <= 0.040_45 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
}

/** OKLab coordinates of a colour as a viewer with `type` would see it. */
function seenAs([r, g, b]: RGBA, type: string): [number, number, number] {
  const lin = [r, g, b].map(toLinear)
  const [lr, lg, lb] = CVD[type].map(row =>
    Math.min(1, Math.max(0, row[0] * lin[0] + row[1] * lin[1] + row[2] * lin[2])),
  )
  const l = Math.cbrt(0.412_221_470_8 * lr + 0.536_332_536_3 * lg + 0.051_445_992_9 * lb)
  const m = Math.cbrt(0.211_903_498_2 * lr + 0.680_699_545_1 * lg + 0.107_396_956_6 * lb)
  const s = Math.cbrt(0.088_302_461_9 * lr + 0.281_718_837_6 * lg + 0.629_978_700_5 * lb)
  return [
    0.210_454_255_3 * l + 0.793_617_785 * m - 0.004_072_046_8 * s,
    1.977_998_495_1 * l - 2.428_592_205 * m + 0.450_593_709_9 * s,
    0.025_904_037_1 * l + 0.782_771_766_2 * m - 0.808_675_766 * s,
  ]
}

function distance(theme: string, a: string, b: string, type: string, prefs: Prefs): number {
  const p = seenAs(prefColor(theme, a, prefs), type)
  const q = seenAs(prefColor(theme, b, prefs), type)
  return Math.hypot(p[0] - q[0], p[1] - q[1], p[2] - q[2])
}

describe('colour vision palettes', () => {
  const types = Object.values(ColorVision).filter(v => v !== ColorVision.Default)
  for (const theme of Object.keys(THEMES)) {
    for (const type of types) {
      const prefs: Prefs = { cvd: type }

      it(`${theme} / ${type}: state colours read as text (>= 4.5:1)`, () => {
        for (const token of ['--color-danger', '--color-success', '--color-warning']) {
          expect(minOnSurfaces(theme, token, prefs), token).toBeGreaterThanOrEqual(4.5)
        }
        const base = prefColor(theme, '--color-bg-base', prefs)
        expect(contrast(base, prefColor(theme, '--color-danger', prefs))).toBeGreaterThanOrEqual(
          4.5,
        )
      })

      // OKLab distance as the viewer sees it: 0.15 keeps danger and success
      // clearly apart (the default palette sits near 0.05 for red-green
      // deficiencies), 0.1 keeps warning apart from both.
      it(`${theme} / ${type}: danger, success and warning stay apart for that viewer`, () => {
        expect(
          distance(theme, '--color-danger', '--color-success', type, prefs),
        ).toBeGreaterThanOrEqual(0.15)
        expect(
          distance(theme, '--color-danger', '--color-warning', type, prefs),
        ).toBeGreaterThanOrEqual(0.1)
        expect(
          distance(theme, '--color-success', '--color-warning', type, prefs),
        ).toBeGreaterThanOrEqual(0.1)
      })
    }

    it(`${theme}: the red-green palettes separate danger from success better than the default`, () => {
      for (const type of ['protanopia', 'deuteranopia']) {
        expect(
          distance(theme, '--color-danger', '--color-success', type, { cvd: type }),
        ).toBeGreaterThan(distance(theme, '--color-danger', '--color-success', type, {}))
      }
    })
  }
})
