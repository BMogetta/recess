/**
 * SFX asset catalog — single source of truth for all UI sound URLs.
 *
 * ## Adding a new sound
 * 1. Self-host the file under `frontend/public/` (UI sounds live in
 *    `public/sfx/ui/`, with their sources in its `LICENSE.txt`) or upload it
 *    to a CDN with stable URLs.
 * 2. Add the URL to the appropriate category below. Self-hosted files use a
 *    root-relative URL (`/sfx/ui/<file>.mp3`).
 * 3. Name the key in a sound map: a game's `sounds.ts` or a UI sound profile
 *    (`uiSounds.ts`). Feature code never plays a key directly.
 *
 * ## Naming convention
 * Keys follow `{category}.{action}` dot notation:
 *   - game.*           — abstract game state (turn, win, lose, round end, start)
 *   - card.*           — physical card interactions (play, draw, shuffle)
 *   - chip.*           — chip / token interactions (score, accumulate)
 *   - dice.* / die.*   — dice interactions (shake, throw)
 *   - ui.{profile}.*   - the UI sound profiles' files, one key per event
 *                        (`ui.classic.button`)
 *
 * ## URL requirements
 * - Must be a direct link to an audio file (mp3, ogg, wav).
 * - A CDN URL must support CORS (UploadThing, S3, Cloudflare R2 all do) and
 *   its host must be in the CSP `connect-src`; self-hosted files are
 *   same-origin and need neither.
 * - The engine caches each URL for good (Cache API), so a changed sound gets
 *   a new URL: self-hosted files are named after their source, never after
 *   the slot they fill.
 * - Prefer short files (<100KB) to keep cache small.
 */

/** Root-relative URL of a self-hosted UI sound in `public/sfx/ui/`. */
const ui = (file: string) => `/sfx/ui/${file}.mp3`

const CATALOG = {
  // -- Game (abstract state) -------------------------------------------------
  'game.card_play': [''] as readonly string[],
  'game.card_draw': [''] as readonly string[],
  'game.my_turn': '',
  'game.round_end': '',
  'game.win': '',
  'game.lose': '',
  'game.draw': '',
  'game.start': '',
  'game.elimination': '',

  // -- Card (physical card interactions) -------------------------------------
  // card.play      → card-place-1..4
  // card.draw      → card-slide-1..8
  // card.deal      → card-fan-1,2         (fan-out / initial deal)
  // card.discard   → card-shove-1..4      (shoved discard)
  // card.shuffle   → card-shuffle         (one-shot)
  // card.pack_open → cards-pack-open-1,2  (ceremonial round start)
  // card.pack_pull → cards-pack-take-out-1,2
  'card.play': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJgAw2OFQYpchrAMPN8FHU0qGLwWsmy4fRQlod',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJzx6a4SSrZAr9XyTpu6lRYVCaFNUj7skdEPBQ',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ54M7vpf4VO8sDmnuZowCJA1Ii2dWFE7hk0xc',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJwcGQdHYy6OkpXxSlaIoWrRjP1zKtC3wgNQsM',
  ] as readonly string[],
  'card.draw': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJKz3NfQETjhX4ny3sKPOiL0Rwk8F9fGm6S2Nz',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJGi6vEHBaMs1WRwnO20GZkpFAxBogv3IT4PSf',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ1iaiVgLAJ6SxHvw5zMjT4Cku0FPfald1gZKs',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJr6p9m7Q3hZmK7Jo1fBMHVytdO5Dq94NjUiGS',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJuwD8jaK8Nkf156M2nDezK3pEqshiSTmv4JGr',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJMbaBPwKoCDkJVbf9Zu6BKdEv4Re25OX7czal',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJCiLjbmGc1l9JOqIitjfokQGmKFuhdAbEw26a',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJW3JdKLPNLr8MyGZV3ascuj4gJKYz2CSwmAR6',
  ] as readonly string[],
  'card.deal': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJruKNsf3hZmK7Jo1fBMHVytdO5Dq94NjUiGS6',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJcMXGA6gPxfoWns3qmeASKkLHp2Fu4b8EaJdt',
  ] as readonly string[],
  'card.discard': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJwCLUlQYy6OkpXxSlaIoWrRjP1zKtC3wgNQsM',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ1OTKCnLAJ6SxHvw5zMjT4Cku0FPfald1gZKs',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJDQorxlCxuGba6I0PywrK5N3pR8dFA4lYqQeX',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJYIrEcjzAChspVL41dX3oMBOZ76Slf0tkK8Pa',
  ] as readonly string[],
  'card.shuffle': 'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ9D6Ke4ccCnbi8uDf6Gz0lR7yOreqPQ2IwkKT',
  'card.pack_open': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJvBILUh5OnHC8l9VGJ40RfgFQTy3pDjzqkIKS',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJn3MpzJe1ZgTPSr4d8XDaeMC2zA0vhKkjmoEQ',
  ] as readonly string[],
  'card.pack_pull': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ6JpvM1T8Y7L3BHRCSou0GDh2ndVFxkEcfMaO',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJbqwRfjvpYGDsc8rhzgnwx6Jvu7Ue2B9lIZi5',
  ] as readonly string[],

  // -- Chip (tokens / scoring / accumulation) --------------------------------
  // chip.place   → chip-lay-1..3          (single token placement)
  // chip.collide → chips-collide-1..4     (impact — pot / result)
  // chip.handle  → chips-handle-1..6      (score updates)
  // chip.stack   → chips-stack-1..6       (accumulation — counter rising)
  'chip.place': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ5ZLvXW7f4VO8sDmnuZowCJA1Ii2dWFE7hk0x',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJr6QdkTW3hZmK7Jo1fBMHVytdO5Dq94NjUiGS',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJJR9xJDuU2B3AizkubHGm6CDn4L7WxocewPls',
  ] as readonly string[],
  'chip.collide': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJgYIkzdQYpchrAMPN8FHU0qGLwWsmy4fRQlod',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ4DVbe5UpLNdqz8i17KFTbo5nEZykwxYu92e6',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ5gXU9Uf4VO8sDmnuZowCJA1Ii2dWFE7hk0xc',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJzgXCRbrZAr9XyTpu6lRYVCaFNUj7skdEPBQt',
  ] as readonly string[],
  'chip.handle': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJwr9CfTSYy6OkpXxSlaIoWrRjP1zKtC3wgNQs',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJxgnX3i6CRbsBUTM1ewYVHL5pN4irDSJFPhK0',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJGRyWslaMs1WRwnO20GZkpFAxBogv3IT4PSfa',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJS5OqEOW4kOBFvcXaZYfNejRLECmiHgUpADQ1',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJYkyMn1zAChspVL41dX3oMBOZ76Slf0tkK8Pa',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ2omnMSt5L7gtIqvwTD8WjxRKZH9r0pkzy6um',
  ] as readonly string[],
  'chip.stack': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJr6eVvAp3hZmK7Jo1fBMHVytdO5Dq94NjUiGS',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ3TkDj1sxUN5JnzEPicxDaqLW09GdeH6wh8l7',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJovDBSaBVGsFiUqphkVDAN7Lzwr62evEcYWm0',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJDUmBzoCxuGba6I0PywrK5N3pR8dFA4lYqQeX',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJNjpdfARmrcyA94sZj6QPvlOXCYpBo7JgqdkE',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ9QgCYBaccCnbi8uDf6Gz0lR7yOreqPQ2IwkK',
  ] as readonly string[],

  // -- Dice (randomness / spinners) ------------------------------------------
  // dice.grab  → dice-grab-1,2            (pickup)
  // dice.shake → dice-shake-1..3          ("thinking" / loader)
  // dice.throw → dice-throw-1..3          (multi-die roll)
  // die.throw  → die-throw-1..4           (single die roll)
  'dice.grab': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJpRygyRCIp8Vtj4eDxyXQwWa0ARd9HKCGbFi5',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJhg2ZGTJj3ADCI5xnrFQigRyEUV7wHZpmNOfG',
  ] as readonly string[],
  'dice.shake': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJF96b9T1fXlKhQOwuvrDYjeciAU4z7VJ6SWpk',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJ31zUHbxUN5JnzEPicxDaqLW09GdeH6wh8l7m',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJY4OTWuzAChspVL41dX3oMBOZ76Slf0tkK8Pa',
  ] as readonly string[],
  'dice.throw': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJgINxVYKQYpchrAMPN8FHU0qGLwWsmy4fRQlo',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJRXIS8CknFiPhpteSsM4jk9D86bzEHxBOafCU',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJJEYQUfwuU2B3AizkubHGm6CDn4L7WxocewPl',
  ] as readonly string[],
  'die.throw': [
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJlAquOGHAqPzRYN6uLM3mEfoOhTtnbW59BreZ',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJRfwt8jknFiPhpteSsM4jk9D86bzEHxBOafCU',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJpazwLOIp8Vtj4eDxyXQwWa0ARd9HKCGbFi5B',
    'https://l4kdz58q3w.ufs.sh/f/emSxdi95EKfJhK8nVOZJj3ADCI5xnrFQigRyEUV7wHZpmNOf',
  ] as readonly string[],

  // -- UI sound profiles (uiSounds.ts) ---------------------------------------
  // Sources and licences: public/sfx/ui/LICENSE.txt and docs/credits.md.
  // Events a profile keeps silent have no key.
  'ui.classic.button': ui('i-click-001'),
  'ui.classic.chat_receive': ui('i-glass-002'),
  'ui.classic.dm_send': ui('i-drop-003'),
  'ui.classic.dm_receive': ui('r-chat-chime'),
  'ui.classic.invite': ui('d-threetone1'),
  'ui.classic.friend_request': ui('i-question-004'),
  'ui.classic.notification': ui('i-confirmation-001'),
  'ui.classic.match_found': ui('d-threetone2'),
  'ui.classic.error': ui('g-soft-error-3-min'),

  'ui.tabletop.button': ui('m-impactwood-light-000'),
  'ui.tabletop.chat_send': ui('m-impactsoft-medium-000'),
  'ui.tabletop.chat_receive': ui('m-impactwood-light-003'),
  'ui.tabletop.dm_send': ui('m-impactplank-medium-001'),
  'ui.tabletop.dm_receive': ui('m-impactplank-medium-000'),
  'ui.tabletop.invite': ui('m-impactbell-heavy-001'),
  'ui.tabletop.friend_request': ui('m-impactbell-heavy-002'),
  'ui.tabletop.notification': ui('m-impactglass-medium-000'),
  'ui.tabletop.match_found': ui('x-bell-double'),
  'ui.tabletop.error': ui('m-impactplate-heavy-000'),

  'ui.minimal.button': ui('i-click-002-min'),
  'ui.minimal.chat_receive': ui('r-chat-chime-min'),
  'ui.minimal.dm_receive': ui('g-soft-dm-receive-1-min'),
  'ui.minimal.invite': ui('i-confirmation-001-min'),
  'ui.minimal.friend_request': ui('g-soft-friend-request-1-min'),
  'ui.minimal.notification': ui('g-soft-notification-2-min'),
  'ui.minimal.match_found': ui('g-soft-match-found-1-min'),
  'ui.minimal.error': ui('g-soft-error-1-min'),

  'ui.retro.button': ui('g-button-3'),
  'ui.retro.chat_send': ui('g-chat-send-4'),
  'ui.retro.chat_receive': ui('g-chat-receive-4'),
  'ui.retro.dm_send': ui('x-dm-send-1-down5-soft'),
  'ui.retro.dm_receive': ui('o-coin-double1'),
  'ui.retro.invite': ui('g-invite-2'),
  'ui.retro.friend_request': ui('g-friend-request-1'),
  'ui.retro.notification': ui('g-notification-1'),
  'ui.retro.match_found': ui('g-match-found-1'),
  'ui.retro.error': ui('g-error-2'),
} as const satisfies Record<string, string | readonly string[]>

export type SfxId = keyof typeof CATALOG

/** The union of possible catalog entry types (single URL or array of URLs). */
export type CatalogEntry = string | readonly string[]

export { CATALOG }
