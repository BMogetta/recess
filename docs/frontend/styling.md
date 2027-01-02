# Styling Guide

CSS Modules for all component styles. Design tokens and utility classes live in `frontend/src/styles/global.css`.

## Token Architecture

Three layers, from raw values to usage:

### 1. Primitives (never use directly)

Color ramps: `amber`, `ink`, `parchment`, `obsidian`, `sand`, `slate`, `indigo`, `ivory`, `moss`, `charcoal`. Plus semantic: `danger`, `success`, `warning`.

### 2. Semantic Tokens (use these)

Theme-aware variables that change based on `[data-theme]`:

```css
/* Backgrounds */
--color-bg-base          /* page background */
--color-bg-surface       /* card/panel background */
--color-bg-elevated      /* raised elements */
--color-bg-hover         /* hover state */
--color-bg-overlay       /* modal backdrop */

/* Text */
--color-text-primary     /* main text */
--color-text-secondary   /* supporting text */
--color-text-muted       /* disabled/subtle text */

/* Interactive */
--color-interactive      /* buttons, links, accents */
--color-interactive-hover
--color-interactive-dim
--color-interactive-glow

/* Borders */
--color-border
--color-border-bright

/* Status */
--color-danger
--color-success
--color-warning

/* Focus */
--color-focus-ring
```

### 3. Themes

Four built-in themes, switchable at runtime via `data-theme` attribute on `<html>`:

| Theme | Attribute | Vibe |
|-------|-----------|------|
| Dark (default) | `data-theme="dark"` | Amber gold on near-black ("Midnight Tavern") |
| Light | `data-theme="light"` | Brown ink on warm cream ("Illuminated Manuscript") |
| Slate | `data-theme="slate"` | Indigo on cold blue-grey ("Strategy Room") |
| Ivory | `data-theme="ivory"` | Moss green on clean white ("Academy Hall") |

### 4. Player preferences

Settings > Appearance and Settings > Accessibility add preferences on top of
the theme.
`lib/preferences.ts` (`applyPreferences`, called by the settings store) mirrors
each one onto an attribute of `<html>`, and `styles/preferences.css`, loaded
after `global.css`, maps the attributes to token values. Components never read
the settings: they use the tokens, so every preference works in every theme
and in every component that follows these rules.

| Preference | Attribute | Tokens it moves |
|------------|-----------|-----------------|
| Font family | `data-font` | `--font-body` (and `--font-display` for Atkinson Hyperlegible and OpenDyslexic) |
| Font size | `data-font-size` | root `font-size` (87.5% / 112.5%), so every `rem` token follows |
| Accent colour | `data-accent` | `--color-interactive*`, glow, borders; the focus ring is mixed from the accent |
| Density | `data-density` | `--density`, the multiplier inside every `--space-N` |
| Hand card size | `data-hand-size` | `--hand-card-scale` (0.85 / 1 / 1.2), the multiplier the game layouts apply to the own hand's card width (`GameTable` bottom seat, Containment Protocol's own hand) |
| Table style | `data-table-style` | none: `GameTable.module.css` drops the game's table material for the plain felt (`felt`); the default `material` sets no attribute |
| Table perspective | `data-table-tilt` | `--table-plane-transform`: `none` (flat) or the tilt of the `GameTable` plane (far seat and felt), which leans away around its near edge while the own seat stays upright; tilted, the plane is a stacking context, so the seats stay above flying cards; it eases in over `--motion-scale` (none under reduced motion) |
| Cursor style | `data-cursor` | every `--cursor-*` token with an image (`auto`, `default`, `pointer`, `text`, `grab`, `grabbing`, `not-allowed`, `wait`, `progress`): an image of the set (`clean`, `ink`, `tabletop`) at 1x and 2x with the keyword as fallback; the default `system` sets no attribute, and high contrast resets every token to its keyword |
| High contrast | `data-contrast` | secondary and muted text (7:1), opaque borders (3:1), opaque `--color-bg-overlay`, no grain, no game table vignette, felt edge shade or pool of light (`--color-room-edge`, `--color-felt-edge`, `--color-table-light`), the opaque card border as table card rim (`--color-card-rim`), and always plain felt instead of a game material |
| Colour vision | `data-cvd` | `--color-danger`, `--color-success`, `--color-warning`, `--color-sheet-tint-*` |
| Animation speed | `data-motion` | `--motion-scale` (1, 0.5, 0); reduce motion maps to 0 too |

`styles/__tests__/preferences-contrast.test.ts` parses `preferences.css` and
checks, for every theme: accent text and fills at 4.5:1 and the focus ring at
3:1 for each accent; high contrast text and borders; colour vision palettes
at 4.5:1 that stay apart when the deficiency is simulated; every text token
(and each accent) at 4.5:1 on the game table's room and felt, including
under the full vignette, the shaded felt edge and the pool of light; and for
each game table material, a cap on its line contrast against its own paper
(1.15:1, crossing lines 1.3:1), card faces at least 1.1:1 from the open paper
and its pool of light, text at 4.5:1 on the paper, its lines, light and shaded
edge, and the table card rim at 2:1 on every felt and material surface and on
board wells (3:1 and opaque in high contrast); the rim alone separates cards
where face and ground sit near 1:1 (plain felt, dark shaded edges, wells). A new token that
one of these preferences should move goes into `preferences.css` for all four
themes, and the test keeps it honest.

Colour vision palettes only make colour a better cue; it is never the only
one. Game factions, cable colours and goods also differ by glyph, letter or
shape (Borderwatch faction glyphs, Containment Protocol letters and pip
shapes, Central Yard token outlines). Follow that for any new colour-coded
piece.

## Spacing

Always use `--space-N` tokens. Never hardcode pixel values for spacing.

```
--space-1: 4px    --space-5: 20px    --space-10: 40px
--space-2: 8px    --space-6: 24px    --space-12: 48px
--space-3: 12px   --space-7: 28px
--space-4: 16px   --space-8: 32px
```

Each value is multiplied by `--density` (1, or 0.75 with the compact density
preference), so spacing written with the tokens follows the preference.

## Typography

```css
--font-display: "Cinzel"        /* headings, serif */
--font-mono: "JetBrains Mono"   /* the house face, monospace */
--font-body: var(--font-mono)   /* body and control text; the font preference swaps it */

--text-xs through --text-2xl    /* all rem-based, scaled by --font-scale */
```

Use `--font-body` for text and form controls, so the font family preference
reaches it. The preference faces (Atkinson Hyperlegible, OpenDyslexic, Libre
Baskerville) are self-hosted under `public/fonts/<family>/` with their SIL
OFL licence file, declared in `styles/fonts.css` and never preloaded: a
browser fetches a face only once text uses it, so only the chosen one loads.

`--font-scale` is a unitless multiplier (default `1`) for the viewport steps
below. All `--text-*` tokens are pre-multiplied -- never multiply by
`--font-scale` again. The font size preference scales the root font size
instead, so it composes with these steps.

## Motion

Write every CSS duration as `calc(<time> * var(--motion-scale))` (or use
`--transition`, which already is), so the animation speed preference reaches
it. Motion (the `motion` package) has no global multiplier: with speed none
or reduce motion, `MotionGlobalConfig.skipAnimations` finishes every
animation instantly; for speed fast, wrap a transition in `scaleTransition(t,
useMotionScale())` (`hooks/useMotionPreference`). Use
`useReducedMotionPreference()` instead of Motion's `useReducedMotion()`,
which only reads the OS setting. Timings that gate game logic (dice roll
timers) keep their speed and only honour reduce motion.

## Z-Index Scale

```
--z-base: 0         --z-sticky: 200           --z-popover: 350   --z-noise: 9999
--z-raised: 50      --z-floating-window: 250  --z-confirm: 375   --z-devtools: 10000
--z-dropdown: 100   --z-modal: 300            --z-toast: 400
```

`--z-popover` sits above `--z-modal` so a menu opened inside a dialog is not
hidden behind it. `--z-floating-window` (the floating notepad) sits above the
game table and the sticky navbar and below modals, popovers and toasts.
`--z-devtools` (the dev preview controls) tops everything, so they stay
reachable over any modal or toast a scenario shows.

## Overlays: popovers and menus

Dropdowns, popovers and menus overlay content in a z-layer anchored to their
trigger; they never displace layout. Use `src/ui/popover`:

```tsx
import { Menu, MenuItem, MenuSeparator, Popover, usePopover } from '@/ui/popover'

// Panel (filters, notifications, a small form)
const pop = usePopover() // { open, setOpen, close, toggle, anchorRef, id, triggerProps, popoverProps }
<button {...pop.triggerProps}>Filters</button>
<Popover {...pop.popoverProps} placement='bottom-start' aria-label='Filters'>...</Popover>

// Action menu
<Menu label='Account' trigger={<Avatar />} testId='user-menu'>
  <MenuItem onClick={openProfile}>Profile</MenuItem>
  <MenuSeparator />
  <MenuItem danger onClick={logout}>Log out</MenuItem>
</Menu>
```

What the primitive handles:

- Portaled to `<body>` with `position: fixed` at `--z-popover`, so it never
  moves the page and is not clipped by an `overflow` or size container.
- Collision handling: flips to the opposite side when there is no room and
  shifts along the edge to stay 8px inside the viewport. The room left on the
  chosen side is exposed as `--popover-max-height` / `--popover-max-width`;
  long content scrolls inside it.
- Closing: Escape (returns focus to the trigger), a press outside, or focus
  leaving the panel. Tab past the last control (any Tab in a menu) closes it
  and continues from the trigger; Shift+Tab before the first control lands
  on the trigger. Presses and focus inside nested portals rendered by its
  children count as inside. Escape follows the shared overlay stack (see
  below): a popover opened inside a dialog closes before the dialog, and a
  confirmation opened from the panel closes before the panel.
- Known limit: a plain `ModalOverlay` (`--z-modal`) opened by something else
  while a page-level popover (friends, messages) is open renders under that
  popover. Close the popover before opening a modal from outside it.
  `ConfirmDialog` sits at `--z-confirm`, above popovers, for exactly the
  case of a confirmation opened from inside one.
- Focus: moves to the first focusable element on open (`initialFocus` can
  pick another target, the panel itself, or nothing).
- ARIA: `usePopover` sets `aria-haspopup`, `aria-expanded` and
  `aria-controls`; the panel defaults to `role="dialog"` with
  `aria-modal="false"`. `Menu` uses `role="menu"` with arrow keys, Home and
  End, and returns focus to its trigger after an item runs.
- `anchor` takes a ref or a function returning an element, so a panel owned
  elsewhere can hang from a trigger by DOM id (the DM inbox uses the header
  envelope).
- `unstyled` drops the default surface (gradient background, bright border,
  `--radius-lg`, raised shadow) when the panel brings its own.

Full dialogs (settings, the rulebook, confirmations) stay modal on
`ModalOverlay`. It traps focus for the dialog inside it:

- On open, focus moves to the first focusable element, or to the heading
  named by `aria-labelledby` when there is none. A child that already
  focused something (`autoFocus`) keeps it.
- Tab and Shift+Tab wrap inside the dialog; focus that escapes some other
  way is pulled back.
- On close, focus returns to the element that opened the dialog, unless
  focus had already moved elsewhere on purpose.
- Popovers opened from inside the dialog count as inside, even though they
  are portaled: their own Tab handling runs first and hands focus back to
  the trigger.
- With stacked dialogs (a confirmation opened from a dialog), only the
  newest one traps focus.

Escape closes one overlay per press, the newest open one. `ModalOverlay`,
`Popover` and the room's `RoomPanel` register with `useEscapeLayer` from
`src/ui/escapeStack.ts`, a single stack ordered by when each layer opened:
a confirmation over Settings closes and leaves Settings open, a popover
inside a dialog closes before the dialog. A widget inside a layer that
handles Escape itself calls `preventDefault` and keeps the key, and Escape
during IME composition is ignored. A new overlay that closes on Escape uses
`useEscapeLayer` (mounted only while open) instead of its own document
listener.

Confirm a destructive action (remove a friend, block a player) with
`ConfirmDialog` from `src/ui/confirm`, not `window.confirm` or a one-off
modal. It is an `alertdialog` on `ModalOverlay` with a title, a message, a
Cancel button (first, so it takes the initial focus) and a confirm button
(`btn-danger` unless `danger={false}`). `pending` disables both buttons and
ignores Escape and backdrop clicks while the action runs. Render it inside
the component that opens it: from a popover's children it counts as inside
the popover, and `--z-confirm` keeps it above the panel.

## Utility Classes

```css
.btn .btn-primary .btn-secondary .btn-ghost .btn-danger .btn-sm
.input .label
.card
.badge .badge-amber .badge-muted
.divider
.skeleton .pulse .page-enter
```

Native `<select>` elements need no class for their arrow: `global.css` sets
`appearance: none` on every single-choice select and draws a caret from
`--color-text-secondary`, inset `--space-3` from the right edge, with
`padding-right` reserved for it. It works with `.input` and with module
classes, in every theme and accent, and forced-colours mode gets the platform
arrow back. Set background and padding on a select with longhands or a
single-class rule. An inline style, a compound selector or a pseudo-class rule
using the `background` or `padding` shorthand would wipe the caret or its
room.

## Rules

- **CSS Modules** for all page and component styles
- **Never use `!important`**
- **Never hardcode colors** -- always use semantic tokens
- **Never use primitives** (`--slate-900`) -- use semantic (`--color-bg-surface`)
- Borders, radius, shadows: raw `px` (they don't scale with font)
- Buttons: always `.btn` + variant class, never inline styles

## Responsive

Desktop-first. Default styles target 1280px+. Use `max-width` media queries to adapt down:

| Breakpoint | Target |
|-----------|--------|
| `1024px` | Small desktop / laptop |
| `768px` | Tablet: collapse sidebars |
| `640px` | Mobile: single column |

No `min-width` in CSS `@media` or `@container` queries (`scripts/check-css-rules.mjs` fails on it). For font scaling on small screens, adjust `--font-scale` on `:root`.

## Cursors

Write cursors as tokens, `cursor: var(--cursor-pointer)`, never the keyword
(`scripts/check-css-rules.mjs` fails on `cursor: pointer` and the other
keywords that have a token). `global.css` defines each token as its system
keyword and sets them on the elements whose cursor otherwise comes from the
browser (`html`, links, text inputs); the cursor style preference swaps them
for a bundled set. The sets live in `public/cursors/<set>/` as 32px PNGs with
a 64px `@2x` copy and the set's licence; `styles/__tests__/cursor-style.test.ts`
checks every token of every set against those files. Sources, licences and
hotspots: [`docs/credits.md`](../credits.md). The resize tokens
(`--cursor-ew-resize`, `--cursor-ns-resize`, `--cursor-nwse-resize`, for the
grips of a floating window) have no images and stay the system keyword in
every set.

## Accessibility (WCAG 2.1 AA)

- Semantic elements: `<button>` for actions, `<a>` for navigation
- Every `<input>` needs `<label>` via `htmlFor` or `aria-label`
- Focus rings: never `outline: none` without `box-shadow` using `var(--color-focus-ring)` (mixed from the accent, 3:1 on every surface), in the same rule or in a `:focus-visible` / `:focus` rule for the same selector in the same file. Another cue (a background change, an accent bar) does not replace the ring. `scripts/check-css-rules.mjs` fails on it.
- Colour is never the only cue: pair it with a glyph, letter, shape or pattern
- Dynamic content: `aria-live="polite"` on game state, chat, turn changes
- Game boards: `role` + `aria-label` on non-native elements
- Modals: `role="dialog"`, `aria-modal="true"`, `aria-labelledby`, inside `ModalOverlay` (focus trap)
- Never `div`/`span` with `onClick` -- use `button` or anchor
