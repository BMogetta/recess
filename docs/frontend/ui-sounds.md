# UI sound events

The app outside a game plays ten fixed UI events. Each UI sound profile
(`ui_sound_profile`, Settings > Sound > Interface) maps every one of them to a
catalog key or to silence. The events, categories and profiles live in
`frontend/src/lib/sfx/uiSounds.ts`; the catalog keys
(`ui.{profile}.{event}`) live in `frontend/src/lib/sfx/catalog.ts` and point
at files self-hosted in `frontend/public/sfx/ui/`. How the engine, categories and sound maps
work is in [sound.md](sound.md).

## Events and trigger points

| # | Event | Category | Plays when | Where |
|---|---|---|---|---|
| 1 | `button` | `ui` | The player clicks an enabled app button (`button.btn`), except while a game page is open and except buttons marked `data-no-button-sound` (the DM send button, which plays `dm_send`) | `listenForButtonSounds` in `uiSounds.ts`, mounted in `routes/__root.tsx` |
| 2 | `chat_send` | `chat` | The server accepts the player's room chat message or GIF | `sendMessage` success in `features/room/components/ChatPopover.tsx` |
| 3 | `chat_receive` | `chat` | Another player's room chat message arrives; also a DM from the player whose conversation is open | `chat_message` event in `ChatPopover.tsx`; `dm_received` in `features/friends/components/DMConversation.tsx` |
| 4 | `dm_send` | `chat` | The server accepts the player's DM or GIF | `sendMut` success in `DMConversation.tsx` |
| 5 | `dm_receive` | `notification` | A DM arrives from anyone whose conversation is not open | `dm_received` event in `routes/__root.tsx` |
| 6 | `invite` | `notification` | A `room_invitation` notification arrives | `notification_received` event in `routes/__root.tsx` |
| 7 | `friend_request` | `notification` | A `friend_request` notification arrives | `notification_received` event in `routes/__root.tsx` |
| 8 | `notification` | `notification` | Any other notification arrives (`achievement_unlocked`, `friend_request_accepted`, `ban_issued`), or an admin broadcast (the admin who sent it hears it too) | `notification_received` and `broadcast` events in `routes/__root.tsx` |
| 9 | `match_found` | `queue` | The ranked queue finds a match | `features/lobby/hooks/useQueueEvents.ts` |
| 10 | `error` | `ui` | Any error toast shows: a failed action, or a failed load such as a room refresh or an admin tab; several within one second sound once | `showError` in `ui/Toast.tsx`, through `playErrorSound` |

What the category means:

- `ui` and `chat` play on the interface volume and ignore the notification
  sound toggle and do not disturb: they answer the player's own action or the
  chat they are reading.
- `notification` plays on the notification volume and is silenced by the
  notification sound toggle and by do not disturb.
- `queue` plays on the notification volume and is silenced by the
  notification sound toggle, but not by do not disturb: the player asked for
  the match.

Warning and info toasts (rate limit, maintenance, gateway notices) do not
play `error`. Notifications are not held back while a game page is open, so
an achievement can sound next to the game over cues.

## Current file per profile

Each cell is the file in `frontend/public/sfx/ui/` (without `.mp3`) that the
event plays, through the catalog key `ui.{profile}.{event}`. A dash means the
profile maps the event to silence on purpose. Sources and licences:
`frontend/public/sfx/ui/LICENSE.txt` and [credits](../credits.md#ui-sounds).

| Event | `classic` (default) | `tabletop` | `minimal` | `retro` | `off` |
|---|---|---|---|---|---|
| `button` | `i-click-001` | `m-impactwood-light-000` | `i-click-002-min` | `g-button-3` | - |
| `chat_send` | - | `m-impactsoft-medium-000` | - | `g-chat-send-4` | - |
| `chat_receive` | `i-glass-002` | `m-impactwood-light-003` | `r-chat-chime-min` | `g-chat-receive-4` | - |
| `dm_send` | `i-drop-003` | `m-impactplank-medium-001` | - | `x-dm-send-1-down5-soft` | - |
| `dm_receive` | `r-chat-chime` | `m-impactplank-medium-000` | `g-soft-dm-receive-1-min` | `o-coin-double1` | - |
| `invite` | `d-threetone1` | `m-impactbell-heavy-001` | `i-confirmation-001-min` | `g-invite-2` | - |
| `friend_request` | `i-question-004` | `m-impactbell-heavy-002` | `g-soft-friend-request-1-min` | `g-friend-request-1` | - |
| `notification` | `i-confirmation-001` | `m-impactglass-medium-000` | `g-soft-notification-2-min` | `g-notification-1` | - |
| `match_found` | `d-threetone2` | `x-bell-double` | `g-soft-match-found-1-min` | `g-match-found-1` | - |
| `error` | `g-soft-error-3-min` | `m-impactplate-heavy-000` | `g-soft-error-1-min` | `g-error-2` | - |

`minimal` replaced the `quiet` profile (alerts only). A stored `quiet` reads
as `minimal`: migration `031` rewrote the rows in user-service's settings,
user-service reads a leftover `quiet` as `minimal`, and the frontend renames
a `quiet` in its cached settings on load.

## Changing a sound

1. Add the file to `frontend/public/sfx/ui/`, named after its source (the
   engine caches every URL for good, so a changed sound needs a new file
   name), and record its source and licence in that folder's `LICENSE.txt`
   and in [credits](../credits.md#ui-sounds).
2. Point the event's key `ui.{profile}.{event}` in `catalog.ts` at it, or
   add the key when the event was silent and set it in `UI_SOUND_PROFILES`.
3. Update the table above.

`src/lib/sfx/__tests__/soundMaps.test.ts` fails if a profile misses one of
the ten events, names a key that is not in the catalog, plays another file
than the picks recorded in the test (keep them in step with the table
above), or if a file in `public/sfx/ui/` is unused or missing from its
`LICENSE.txt`.
