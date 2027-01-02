# Frontend Overview

React 19 + TypeScript SPA served via Nginx in Docker. All API calls go through Traefik -- the frontend never talks to services directly.

The image build gzips the hashed JS and CSS under `dist/assets/` (`gzip -9 -k`),
and nginx serves those `.gz` copies with `gzip_static` and `Vary: Accept-Encoding`
to clients that accept gzip; others get the originals.

## Stack

| Layer | Technology |
|-------|-----------|
| Framework | React 19 |
| Routing | TanStack Router (file-based, `src/routes/`) |
| Server state | TanStack Query |
| Client state | Zustand (`src/stores/`) |
| Animations | Motion (Framer Motion fork) |
| Validation | Zod (generated from JSON Schema) |
| i18n | i18next + react-i18next |
| Linting | Biome |
| Testing | Vitest (unit), Playwright (e2e) |
| Telemetry | OpenTelemetry (browser traces + Web Vitals) |

## Directory Structure

```
frontend/src/
  routes/             # file-based routing (TanStack Router)
  features/           # feature modules
  games/              # pluggable game renderers
  stores/             # Zustand stores (split by domain)
  lib/                # API layer, i18n, schema validation
  ui/                 # shared UI components (cards kit, avatar, popover, stage, emoji, gif, reactions, notepad, floating)
  styles/             # global.css (design tokens, themes, utilities)
  utils/              # helpers (testId, etc.)
  locales/            # translation files (en.json, es.json)
```

## Routes

| File | Path | Purpose |
|------|------|---------|
| `__root.tsx` | -- | Root layout, auth check, friends entry and panel, DM inbox |
| `index.tsx` | `/` | Lobby (room list, create game, leaderboard) |
| `login.tsx` | `/login` | GitHub OAuth login |
| `rooms.$roomId.tsx` | `/rooms/:roomId` | Room view (player list, chat, settings) |
| `game.$sessionId.tsx` | `/game/:sessionId` | Active game session |
| `sessions.$sessionId.history.tsx` | `/sessions/:sessionId/history` | Game replay |
| `profile.$playerId.tsx` | `/profile/:playerId` | Player profile |
| `admin.tsx` | `/admin` | Admin dashboard |
| `rate-limited.tsx` | `/rate-limited` | Rate limit error page |

## Feature Modules

Each feature is a directory under `src/features/` with components, hooks, and API calls scoped to that domain:

| Feature | Purpose |
|---------|---------|
| `auth` | GitHub OAuth login flow |
| `lobby` | Room browsing, creation, matchmaking queue UI |
| `room` | Room management, player list, chat, settings |
| `game` | Game board, turn timer, pause/surrender, replay |
| `profile` | Public profile (avatar, display name, pronouns, bio, title, favorite game, banner), stats, achievements, match history; avatar builder and profile editor on your own profile |
| `friends` | Friends list, friend requests, DM conversations |
| `notifications` | Toast notifications, notification center |
| `admin` | Admin tools |
| `errors` | Error screens, 404, splash |
| `devtools` | React/Router/Query devtools (dev only) |

Features import directly from subfolders -- there are no barrel exports.

Routes are code split (`autoCodeSplitting`), but a route's `validateSearch`,
`beforeLoad` and their imports stay in the eager route tree, which ships with
the entry bundle. Import only small modules there: the dev preview routes
validate against `games-preview/options.ts` and `page-preview/options.ts`,
which hold the option lists and import no components, so the previews load
only when their route does.

The dev preview pages (`/dev/games` renders every game, kit and gallery from
fixtures, `/dev/preview` renders the app's pages against a mock backend;
development builds only) take nothing from the page's layout: every control
(game or page, scenario, theme, language, reset, and on a game the Reject
next move and Opponents react tools) lives in `PreviewControls`
(`src/features/devtools/`), a floating button at `--z-devtools` (above
modals and toasts) that opens a small panel. The button is dragged with the
pointer or moved with the arrow keys, stays inside the viewport, and keeps
its position and whether the panel is open in localStorage. Escape closes the
panel (it is an Escape stack layer). While a scenario shows a modal dialog,
the dialog's focus trap keeps keyboard focus inside it, so the controls are
reached with the pointer there. A game renders
below a stand-in of the app header with the same box, so it gets the height
it has in a real session. The URL holds the selection (`game`, `scenario`,
`theme`, `lang`; `page`, `room`, `lobby` on `/dev/preview`).

## Stores

State is split across five domain-focused Zustand stores under `src/stores/`:

| Store | File | Responsibility |
|-------|------|----------------|
| `useAppStore` | `store.ts` | Current player, DM overlay target |
| `useSocketStore` | `socketStore.ts` | `GatewaySocket` lifecycle (connect/disconnect) |
| `useRoomStore` | `roomStore.ts` | Active room id, view, owner, settings, spectator flag/count, presence map, `joinRoom`/`leaveRoom` |
| `useQueueStore` | `queueStore.ts` | Matchmaking status (`idle` / `queued` / `match_found`) |
| `useSettingsStore` | `settingsStore.ts` | Resolved player settings with localStorage cache + backend sync |

Every settings change goes through `applyPreferences` (`src/lib/preferences.ts`),
which mirrors the visual preferences onto `<html>` attributes that
`styles/preferences.css` turns into tokens (see `docs/frontend/styling.md`,
"Player preferences"). The do-not-disturb window is checked on the client by
`isQuietHours` (`src/lib/quietHours.ts`): notifications keep arriving and are
stored, and while the window is on the SFX engine plays no notification sound.
Any future toast for an incoming notification must check it too. The "game
invites from non-friends" preference is enforced by user-service
(`CanInviteToGame` gRPC, see `shared/contracts.md`), not by the client. Its
control in Settings is hidden behind the `game-invites-enabled` flag (default
off) until a service creates game invites, so it never offers a choice that
blocks nothing.

The Settings dialog (`src/ui/Settings.tsx`) groups the settings into six
categories: Appearance (theme, accent, density, friends entry, language, emoji
skin tone), Accessibility (font, font size, high contrast, color vision,
animation speed, reduce motion), Gameplay (move hints, confirm move, timer warning), Sound (mute all,
the volume channels and the interface sound profile; see [sound.md](sound.md)), Notifications (notification toggles and sound, do
not disturb with its window and time zone) and Privacy and safety (online
status, allow DMs, game invites, blocked players). On desktop a sidebar lists
the categories (arrow keys, Home and End move between them) and the selected
one shows beside it, scrolling on its own inside a fixed-height dialog. At
640px and below (`useMediaQuery`, matching the CSS breakpoint) the dialog is
a full-screen sheet: the first screen lists the categories with a one-line
live summary each (`categorySummaries`), a tap drills in and Back returns,
focusing the category that was open. A new setting goes into one category's
group in `renderCategory`, and into that category's summary when it is one
players check at a glance. `usePlayerSettingChange` (`src/hooks/`) is the one
way to change a setting from anywhere (optimistic store update, localStorage
cache, debounced backend sync); Settings and the emoji picker both use it.

### Emoji picker

Room chat and direct messages have an emoji button next to the input
(`EmojiPickerButton`, `src/ui/emoji/`). It opens a `Popover` above the input
with search, recently used emoji (a per-device list in localStorage), the
emoji by category and a skin tone row. The picker is
[frimousse](https://frimousse.liveblocks.io) styled with design tokens, and
emoji render with the system emoji font (no image set). Search uses the
Emojibase labels and tags of the app language (en or es). Keyboard: focus
starts in the search, the arrow keys move through the grid and Enter inserts;
recents and skin tones are toolbars (one tab stop, arrow keys inside).
`useInsertAtCaret` inserts the chosen emoji at the caret, replacing any
selection, respects the input's `maxLength` and puts focus back on the input
right after the emoji.

The picker itself (`EmojiPickerPanel`, with frimousse) is a separate chunk:
the button fetches it when a player points at or focuses it, and the open
popover shows the loading line until it arrives, then focuses the search.

The `emoji_skin_tone` setting (`default` plus the five Fitzpatrick tones) is
set from the picker or from Settings > Appearance. The sender's client applies
it when inserting (`applySkinTone`), and only to emoji that have toned
variants. Messages store the final characters, so other players always see
exactly what was sent; nothing re-tones received emoji.

Emojibase data never comes from a CDN: `vite-plugins/emojibase.ts` serves
`/emojibase/<emojibase-data version>/{en,es}/{data,messages}.json` from the
pinned `emojibase-data` package in dev and emits the same files (plus the
licence) into `dist` on build. nginx caches that path as immutable and
gzips it, since a new package version gets a new path. frimousse also keeps
the parsed data in localStorage and checks it against the server with a HEAD
request (ETag) at most once per browser session.

### GIF picker

Next to the emoji button, room chat and direct messages have a GIF button
(`GifPickerButton`, `src/ui/gif/`). It only renders when
`GET /api/v1/dm/gifs/config` says `enabled` (chat-service has a GIPHY key)
and the `chat-gifs-enabled` flag is on. The popover searches GIPHY through
chat-service (`gifs.search`, trending until the player types, a 500 ms
pause in typing before each search, no retries since every uncached search
spends the app-wide GIPHY budget), shows results in two columns with
"Powered by GIPHY" under them, and sends the chosen GIF as a message
(`{ gif_id }`). A 429 or a 503 from GIPHY shows "GIF search is busy, try
again later" inline. GIF messages render with `GifImage`: the 200px
rendition from GIPHY's CDN, `referrerPolicy="no-referrer"`, inside a
play/pause toggle button (a looping animation needs a way to stop it). It
starts playing, or under reduce motion shows the still frame until hovered,
focused or tapped. Privacy and terms: "GIF search (GIPHY)" in `docs/security.md`.

### Quick reactions

During a game, seated players can send a preset reaction (hello, good game,
nice move, wow, oops, thanks) from the smile button in the game top bar
(`ReactionPicker`, a `Menu` from `src/ui/popover`). `useQuickReactions`
(`src/features/game/hooks/`) posts it to game-server
(`POST /api/v1/sessions/{id}/reactions`, rate limited per player), listens for
`quick_reaction` WS events and keeps each sender's latest reaction on screen
for four seconds; a cooldown after each send (3.5 s, just above the server's
refill of one every 3 s) keeps the picker from running into the limit. While
the local player's own reaction is on screen, the picker button shows its
emoji, so the sender sees it even in games that draw no avatar for their own
seat (TicTacToe, Containment Protocol, Bureaucracy, Forged Provenance). A seat a game does not draw (the
second player when spectating TicTacToe) shows no bubble. `SeatReaction` (`src/ui/reactions/`) wraps each seat's avatar in
every game and shows the bubble beside it, hidden from assistive tech; the game
page announces each reaction in a polite live region instead ("Alice: Good
game"). Reactions from players the viewer muted or blocked (the same
user-service lists chat uses) are dropped, and other players' reactions wait
until both lists have loaded (a failed list is refetched every 15 s). Spectators see reactions but have no picker.
Reactions have no sound. The `/dev/games` preview controls have an
"Opponents react" tool to preview the bubbles.

### Notepad

A private notepad for the player's own notes (cards seen, guesses, plans),
at hand on every page. Nothing is written into it automatically. The navbar
has its toggle (`NotepadButton`, `src/ui/notepad/`), which also registers
the rebindable `global.notepad` key (`N` by default), so the key works on
every page with the navbar. The toggle carries `aria-expanded` and
`aria-controls`, and a dot (a ringed circle on its corner, and "has text" in
its accessible name) while the note has text. State lives in the `useNotepad`
store; the root layout wraps every page in `NotepadDock`, which renders the
open panel.

- Storage: one global note in `localStorage` (`recess:notes`), plus the mode
  (`recess:notes:mode`) and the floating window's position and size
  (`recess:notes:window`), every access in try/catch (without storage the
  note lasts for the page's lifetime). It survives the end of a game and
  reloads, and is never sent to the server or to other players. Whether it is
  open is not stored; it stays open across page navigation. The first load
  drops the entries the old per-session notepad left (`recess:notepad:*`).
- Pinned (the default): the panel takes layout space, a column on the right
  of the page on wide screens, sticky below the navbar on pages that scroll
  (AppHeader publishes its height as `--app-header-h`), and a strip between
  the navbar and the page at 768px and below. On the game screen the
  `GameTable` shrinks to make room, so the notepad never covers the board or
  the hand. The dev games preview nests a second `NotepadDock` below its
  stand-in header, which takes the docked panel over while mounted, so the
  column sits where it does on the real game page.
- Floating: a window over the page at `--z-floating-window` (above the table
  and the navbar, below popovers, modals and toasts), always opaque, moved by
  dragging its title bar and resized from its right edge, bottom edge or
  corner (`useFloatingWindow` and `FloatingResizeHandles`, `src/ui/floating/`,
  with the geometry in the unit-tested `floatingMath.ts`). With focus on its
  move handle, arrow keys move it and Shift + arrows resize it. It is clamped
  to the viewport (and moved back inside when the browser window shrinks),
  with a minimum size of 240 by 200 pixels. Below 768px there is no floating
  mode: the notepad always docks and the mode toggle is hidden.
- The pin toggle in the panel header (`aria-pressed` while pinned) switches
  the mode and keeps focus on the toggle in the moved panel. Closing sends it
  back to the navbar; reopening restores the last mode, position and size.
- Behaviour: opening moves focus into the text field (not on touch screens,
  where that would raise the keyboard). Escape with focus inside or the close
  button closes it and returns focus to the toggle. It is not an Escape stack
  layer, so a game's own Escape keeps working while it is open.
  `tests/fit/notepad.spec.ts` checks the docked panel beside every game and on
  the lobby at desktop, tablet and phone sizes, and that the floating window
  leaves the layout alone and stays inside the viewport.

### Private reveals

Something only the local player learns during a game (Root Access Sniffer:
the target's card; Forged Provenance: the crate a rival's Cursed Forgery cost
them at random) shows in `RevealDialog` (`src/ui/reveal/`), a small modal on
`ModalOverlay` with the reveal drawn and named in words. Servers drop a reveal
on the next move, which against a bot is a second later, so the game passes
the reveal its state carries to `useRevealQueue` with a stable `key`; the hook
captures it on arrival, queues it behind any reveal still open and keeps it
until the player closes it (button, Escape or backdrop). A key seen before is
never queued again. While the dialog is open the hand and the game shortcuts
wait (they skip while a modal is open); the other players keep playing
underneath. Reveals that stay in the state while they matter (the card a
Bureaucracy player looked at, Containment Protocol clues) keep their place on
the table instead.

### Seat announcements

What a player says out loud at the table shows as a chat line beside their
seat for ten seconds, for every player including the local one: Root Access
Ping guesses ("Ping you: I guess FIREWALL"), Bureaucracy declarations and
verdicts, Forged Provenance bids and passes, and Containment Protocol clues.
A game wraps its table in `SeatAnnouncements` (`src/ui/announcements/`) and
passes every declaration its state still shows, each with a stable `key`;
new keys are queued (never replacing each other), at most two lines at once
per seat, and a polite live region reads each one with the speaker's name.
`SeatReaction` draws the bubbles from the avatar it wraps, down toward the
felt from the far seats and up from the own seat (`GameTable` marks its seats
with `data-gt-seat`); an own seat without an avatar places
`<SeatAnnouncement playerId={me} standalone />` at the top of its plate. On
a page opened mid-game only the newest line is repeated, and a language
switch relabels the lines on screen. Root Access needs `last_play.guess` from
the server for this; the other games already keep their declarations in
their state.

### Picking a player at the table

A move that targets a player picks them where they sit, never from a list of
names: Root Access Ping, Sniffer, Buffer Overflow, Swap and Reboot (the own
seat too), the Bureaucracy recipient, the Forged Provenance next starter and
the Containment Protocol clue receiver. A game wraps each seat's plate in
`SeatTarget` (`src/ui/seats/`) and provides the pick under way through
`SeatTargetingProvider`: for each seat in it, either a button named after the
action ("Sniff sentinel"), drawn with the dashed target outline and a
crosshair badge and pressed once picked, or a disabled button dimming the seat
with a glyph that says why it cannot be picked (a shield for protected, a
barred circle for out) and the reason in words. Tab reaches every open seat;
number keys stay with the hand. A follow-up choice (the Ping guess) opens in a
`Popover` anchored to the picked seat. When exactly one seat can be picked
(`soleTarget`: one opponent left and no self target) it is picked already and
the play button names it, so no click is needed; Reboot lists the own seat,
so it still asks. Forged Provenance crate reveals stay on the stacks of the
auction floor, which are board objects, not seats.

### Keyboard shortcuts

Every rebindable action is declared once with `defineAppHotkeys` from
`@tanstack/react-hotkeys` (pinned to an exact version) and combined into
`APP_HOTKEYS` (`src/features/shortcuts/catalog.ts`): global actions
(`GLOBAL_HOTKEYS` in `src/ui/shortcuts/`), the hand keys (`HAND_HOTKEYS` in
`src/ui/cards/`), the board stage zoom keys (`STAGE_HOTKEYS` in
`src/ui/stage/`) and each game's own (`src/games/{game}/shortcuts.ts`). An
action has a stable id (saved bindings are keyed by it), a default binding, a
scope (`global`, `hand`, `stage` or the game id) and i18n keys in `meta`.

| Scope | Action | Default |
|---|---|---|
| global | Show or hide the shortcuts list | `?` |
| global | Open or close messages | `C` |
| global | Open or close the friends list | `F` |
| global | Open settings | `,` |
| global | Open or close the notepad | `N` |
| global (fixed) | Close the open dialog or panel | Escape |
| hand | Pick the card at that position | `1` to `9` |
| stage | Zoom in, zoom out, show the whole board | `+` or `=`, `-` or `_`, `0` |
| borderwatch | Confirm the step, claim, pass, draw troop, draw order | Enter or Space, `K`, `P`, `D`, `O` |
| centralyard | Make the selected play, take the guards | Enter or Space, `G` |
| rootaccess | Play the selected card | Enter or Space |
| containmentprotocol | Play, discard the selected card | Enter or Space, `X` |
| bureaucracy | Pass the chosen dossier, judge true, judge false (bluff), look and pass on | Enter or Space, `T`, `B`, `L` |
| forgedprovenance | Pick a relic, pick the forgery, place or add the picked crate, bid, pass | `R`, `X`, Enter or Space, `B`, `P` |
| tictactoe | Mark square 1 to 9 (reading order) | `1` to `9` |

Actions register where they live: `useGameHotkeys(scope, bindings)` in each
game renderer (it activates the game's scope while mounted),
`useHandHotkeys` in `CardHand` and Containment Protocol's own hand, the
stage keys in `BoardStage` (targeted at the board, so they fire only with
focus inside it), help, messages and friends in `GlobalHotkeys` (root
layout, which also renders the one `ShortcutsOverlay`), settings in
`AppHeader`, the notepad in its navbar toggle (`NotepadButton`). `useActionHotkeys` keeps the library default
`ignoreInputs: 'auto'` (typing keys stay in text fields, Enter and Space on
a focused button press it) and disables every action while a modal dialog is
open, except `?` closing the help it opened. Keys without a rebindable action
(arrows and Home or End in a hand, the wheel and arrows on the board, Escape)
are listed from each game's `fixed` shortcuts.

`HotkeysRoot` (root layout) is the `HotkeysProvider`: it passes the player's
`hotkeys` setting (only the bindings that differ from the defaults, `null`
for an unbound action) as TanStack's custom hotkeys and saves every change
back through `usePlayerSettingChange`, so bindings follow the account.
Settings > Keyboard (`KeyboardBindings`) records the next key combination
for an action (`useHotkeyRecorder`; Escape cancels, Backspace unbinds),
refuses one that another action in an overlapping scope uses (TanStack's
`findConflicts` plus `scopesOverlap`, which adds the shared hand and stage
scopes to the games that show them; two games never overlap), and resets one
action or all. Its `single_key_shortcuts` switch suspends every single
character shortcut (WCAG 2.1.4) while chords with Ctrl or Cmd keep working.

`store.ts` re-exports the domain stores so legacy `import { X } from '@/stores/store'` keeps working; new code should import directly from the specific store.

### WebSocket

A single `GatewaySocket` (`src/lib/ws.ts`) replaces the former dual `RoomSocket` + `PlayerSocket`. It connects once at login to `/ws/players/{playerID}` and dynamically subscribes/unsubscribes from room channels via `subscribe_room` / `unsubscribe_room` control messages. All events — player-scoped (queue, DMs, notifications) and room-scoped (game flow, chat, presence) — arrive over this connection.

`useRoomStore` registers a single listener on the gateway to route room-level events (`presence_update`, `owner_changed`, `setting_updated`, spectator counts, connection status) into state.

## API Layer

The API client lives in `src/lib/api.ts`:

- `request<T>(path, init?)` -- base HTTP client with auto-refresh on 401 and OpenTelemetry tracing. A refresh that fails for a transient reason (408, 429, any 5xx including `signing_unavailable`, a network error or a timeout) throws `ApiError(503, 'signing_unavailable')` without redirecting to `/login`; `authRefresh.ts` retries in the background and `SigningNotices` toasts the outage (docs/security.md, "Signing in OpenBao transit")
- `validatedRequest<T>(schema, path, init?)` -- wraps `request()` + Zod validation; throws `SchemaError` on mismatch

The root route's `beforeLoad` loads the player with `loadSessionPlayer()` (`src/lib/sessionBoot.ts`). A transient `/auth/me` failure (408, 429, a 5xx, a network error) does not sign the player out: it goes through the token refresh, which classifies failures the same way. If the refresh works, `/auth/me` is asked again; if it cannot complete, a player already signed in stays signed in, and on a first load the login page shows the outage and returns to the app once the background refresh works (the same path as `ApiError(503, 'signing_unavailable')`). Boot never waits for auth-service to come back, so public pages such as `/dev/games` load without a backend. 401, 403 and other final answers mean signed out.

Sign-in error codes from the GitHub callback (`LOGIN_ERROR_CODES` in `src/lib/authGuards.ts`) are listed in `shared/testdata/auth/login_error_codes.json`. auth-service's handler tests and `loginErrorCodes.test.ts` both compare their list with it, and the frontend test also requires English and Spanish text for each code.

Session-specific endpoints (move, surrender, rematch, pause, etc.) are in `src/lib/api/sessions.ts`.

The gateway URL is built by `wsPlayerUrl(playerId)`; room subscription is handled in-band by the `GatewaySocket`.

### Browser telemetry

`src/lib/telemetry.ts` sends traces, Web Vitals and logs to the collector at `/otlp` in production builds only (never in dev or test mode).

- One client span per API call: `request()` opens it, named `<METHOD> <route template>` (`POST /api/v1/rooms/{id}/leave`, also in `http.route`), and injects `traceparent`, so the services continue the same trace. `pathTemplate` (`src/lib/telemetryScrub.ts`) drops the query string and replaces UUID, number, email and long segments with `{id}`, `{n}`, `{email}` and `{value}`. There is no fetch instrumentation, which would add a second span per call.
- Logs (console errors and warnings through the console bridge, window errors and unhandled rejections) go through a `BatchLogRecordProcessor` (`src/lib/telemetryLogs.ts`): one request per batch, not per line. Each body is scrubbed first: objects are sent only as their type (`[Object]`, `[array(3)]`), UUIDs, emails and long tokens become `<uuid>`, `<email>` and `<redacted>`, each value is cut at 200 characters and the body at 1000 (stacks at 4000).

## Feature flags

Components read Unleash flags with `useFlag` / `useFlagsStatus` from
`@unleash/proxy-client-react`, by the names in `Flags` (`src/lib/flags.ts`).
Until flags are ready every gate keeps its own default, so a page renders the
same with flags unreachable.

The client reads the read-only Unleash frontend API on the app's own origin,
at `/flags` (polled every 15 s). The edge proxy rewrites `/flags/*` to
Unleash's `/api/frontend/*`: Traefik's file provider in compose
(`infra/traefik/config/unleash.yml`), the cluster's IngressRoute in
recess-deploy. Nothing about Unleash is baked into the bundle, so one image
works in every environment.

The client key is a frontend-scoped Unleash token (read-only, one
environment; the environment comes from the token). It differs per
environment, so it arrives at runtime:

- The frontend container reads `UNLEASH_FRONTEND_TOKEN` at start and
  `docker-entrypoint.d/40-runtime-config.sh` writes it into `/config.js`
  (`window.__RECESS_CONFIG__`), which nginx serves uncached and `index.html`
  loads before the app. The file lives under `/var/cache/nginx`, so a
  read-only root filesystem works.
- The Vite dev and preview servers serve the same script from the same env
  var (`vite-plugins/runtimeConfig.ts`).
- Empty, unset or malformed (anything but token characters): the client never
  starts and every flag stays at its default.

Every visitor can read this token, so it must never be an admin or backend
token. In compose, Unleash creates the frontend token from
`INIT_FRONTEND_API_TOKENS` on first start, and the frontend container and the
dev server get the same value (`UNLEASH_FRONTEND_TOKEN` in `.env`, with a dev
default). Unleash creates `INIT_*` tokens only while its token table is
empty, so a volume from before this token needs `make reset`.

## i18n

Two languages supported: English (`en.json`) and Spanish (`es.json`) in `src/locales/`.

Flat namespace with section prefixes: `common.*`, `settings.*`, `lobby.*`, `game.*`, etc. Language changes are persisted in player settings and applied via `i18n.changeLanguage()`.

English is bundled (it is the start language and the fallback); every other locale is its own chunk, loaded by a small i18next backend in `src/lib/i18n.ts` the first time it is needed. `i18n.changeLanguage()` switches only once the bundle has loaded, so text never shows raw keys, and the root route waits for the cached language before the first render. A new locale is one more entry in `LAZY_LOCALES`. Unit tests load Spanish up front in `src/test/setup.ts`.

**Positional keys for cross-service contracts.** When the backend publishes an identifier that the frontend renders as text — e.g. achievement tier names — the backend stores the i18n key, not the resolved string. Achievements follow the positional scheme `achievements.{key}.name`, `achievements.{key}.description`, `achievements.{key}.tiers.{N}.name`, `achievements.{key}.tiers.{N}.description`, with `{{threshold}}` interpolation for tiered descriptions. The registry infra lives in `shared/achievements/`; definitions auto-register from leaf packages via `init()`: `shared/achievements/global/` for game-agnostic achievements and `shared/achievements/games/{game}/` for per-game ones. Binaries that need the registry populated (currently `user-service`) blank-import the packages in their `main.go`. The frontend fetches the aggregated registry from `GET /api/v1/achievements/definitions` via TanStack Query (`keys.achievementDefinitions()`) and resolves the keys through i18next; translations live in `src/locales/{en,es}.json`. Downstream consumers (notification-service, WS events) carry the key verbatim and resolve at render time.

## Games

See [game-packages.md](game-packages.md) for the plugin architecture and package boundaries.
