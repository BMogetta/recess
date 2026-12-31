# UI sound events

The app outside a game plays ten fixed UI events. Each UI sound profile
(`ui_sound_profile`, Settings > Sound > Interface) maps every one of them to a
catalog key or to silence. The events, categories and profiles live in
`frontend/src/lib/sfx/uiSounds.ts`; the files live in
`frontend/src/lib/sfx/catalog.ts`. How the engine, categories and sound maps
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
an achievement can sound next to the game over cues. Every table file in
`tabletop` is also used by some game (for example `card.discard` for
`error`), so a profile file can sound like a game move.

## Current file per profile

"Slot" means the catalog key exists with an empty URL: the event is silent
until a file is added there. A dash means the profile maps the event to
silence on purpose.

| Event | `classic` (default) | `tabletop` | `quiet` | `off` |
|---|---|---|---|---|
| `button` | `ui.click` (slot) | `chip.place` | - | - |
| `chat_send` | `chat.send` (slot) | `card.play` | - | - |
| `chat_receive` | `chat.receive` | `card.draw` | - | - |
| `dm_send` | `chat.dm_send` (slot) | `chip.stack` | - | - |
| `dm_receive` | `notification.dm` (slot) | `chip.handle` | `notification.dm` (slot) | - |
| `invite` | `notification.invite` (slot) | `chip.collide` | `notification.invite` (slot) | - |
| `friend_request` | `notification.friend_request` (slot) | `card.deal` | `notification.friend_request` (slot) | - |
| `notification` | `notification.generic` (slot) | `dice.grab` | `notification.generic` (slot) | - |
| `match_found` | `queue.match_found` (slot) | `card.shuffle` | `queue.match_found` (slot) | - |
| `error` | `ui.error` (slot) | `card.discard` | `ui.error` (slot) | - |

`quiet` shares the classic slots, so a file chosen for a classic slot sounds
in both. To give a profile a different file, add a new catalog key and point
the profile at it.

## Changing a sound

1. Add the file URL to its key in `catalog.ts` (sources and licences:
   [audio-assets.md](audio-assets.md)). Filling a slot makes every profile
   that uses it audible.
2. To use another key for an event, change the profile's entry in
   `UI_SOUND_PROFILES`.
3. Update the table above.

`src/lib/sfx/__tests__/soundMaps.test.ts` fails if a profile misses one of
the ten events or names a key that is not in the catalog.
