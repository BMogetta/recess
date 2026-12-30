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

## Spacing

Always use `--space-N` tokens. Never hardcode pixel values for spacing.

```
--space-1: 4px    --space-5: 20px    --space-10: 40px
--space-2: 8px    --space-6: 24px    --space-12: 48px
--space-3: 12px   --space-7: 28px
--space-4: 16px   --space-8: 32px
```

## Typography

```css
--font-display: "Cinzel"        /* headings, serif */
--font-mono: "JetBrains Mono"   /* code, monospace */

--text-xs through --text-2xl    /* all rem-based, scaled by --font-scale */
```

`--font-scale` is a unitless multiplier (default `1`). Users can change it at runtime. All `--text-*` tokens are pre-multiplied -- never multiply by `--font-scale` again.

## Z-Index Scale

```
--z-base: 0         --z-sticky: 200    --z-popover: 350   --z-noise: 9999
--z-raised: 50      --z-modal: 300     --z-toast: 400
--z-dropdown: 100
```

`--z-popover` sits above `--z-modal` so a menu opened inside a dialog is not
hidden behind it.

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
  children count as inside. Only the innermost open popover answers Escape,
  and it does so before a `ModalOverlay` underneath.
- Known limit: a modal opened by something else while a page-level popover
  (friends, messages) is open renders under that popover, and the first
  Escape closes the popover. Close the popover before opening a modal from
  outside it.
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
`ModalOverlay`.

## Utility Classes

```css
.btn .btn-primary .btn-secondary .btn-ghost .btn-danger .btn-sm
.input .label
.card
.badge .badge-amber .badge-muted
.divider
.skeleton .pulse .page-enter
```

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

Never use `min-width` unless building a genuinely mobile-first component. For font scaling on small screens, adjust `--font-scale` on `:root`.

## Accessibility (WCAG 2.1 AA)

- Semantic elements: `<button>` for actions, `<a>` for navigation
- Every `<input>` needs `<label>` via `htmlFor` or `aria-label`
- Focus rings: never `outline: none` without `box-shadow` using `var(--color-focus-ring)`
- Dynamic content: `aria-live="polite"` on game state, chat, turn changes
- Game boards: `role` + `aria-label` on non-native elements
- Modals: `role="dialog"`, `aria-modal="true"`, `aria-labelledby`
- Never `div`/`span` with `onClick` -- use `button` or anchor
