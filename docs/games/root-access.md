# Game Rules Document: Root Access

## 1. Overview
- **Player count:** 2 to 5 players (free for all, no teams).
- **Typical duration:** multiple short rounds; each round is a handful of turns. A game ends when a player reaches the token goal (section 8).
- **Turn structure type:** Alternating turns in seat order, played over repeated rounds.
- **Hidden information:**
  - Each player sees **their own hand** only. Outside their own turn a hand holds **1** card; during their turn it holds **2**.
  - Everyone sees every **discarded or played card** (face-up, per player), the **face-up set-aside cards** (2-player only), each player's **hand size**, the **deck size**, **Access Tokens**, who is **protected** (Firewall), who is **eliminated** and who has played a **Backdoor** this round.
  - Nobody sees the **draw order of the deck** or the **face-down set-aside card**.
  - Some effects reveal one card privately (Sniffer, Debugger choices; see section 6).
- **Randomness:** the 21-card deck is shuffled at the start of every round. The shuffle is derived from the per-game deal secret and the round number, so replaying the same moves reproduces the same game.

---

## 2. Components (exact counts)

### Deck (21 cards, rebuilt and reshuffled every round)
| id | name | value | quantity | effect summary (full effect in section 6) |
| :--- | :--- | :---: | :---: | :--- |
| `backdoor` | Backdoor | `0` | 2 | No effect; earns a bonus token if exactly one player played or discarded one this round. |
| `ping` | Ping | `1` | 6 | Name a card (not Ping); the target is eliminated if they hold it. |
| `sniffer` | Sniffer | `2` | 2 | Privately look at a target's card. |
| `buffer_overflow` | Buffer Overflow | `3` | 2 | Compare cards with a target; the lower value is eliminated. |
| `firewall` | Firewall | `4` | 2 | Protection from targeting until your next turn. |
| `reboot` | Reboot | `5` | 2 | A player (possibly you) discards their card and draws a new one. |
| `debugger` | Debugger | `6` | 2 | Draw up to 2, keep 1 of up to 3, return the rest to the bottom of the deck. |
| `swap` | Swap | `7` | 1 | Exchange hands with a target. |
| `encrypted_key` | Encrypted Key | `8` | 1 | Must be played if you also hold Swap or Reboot. |
| `root` | Root | `9` | 1 | You are eliminated if you play or discard it. |

Total: 2 + 6 + 2 + 2 + 2 + 2 + 2 + 1 + 1 + 1 = **21**.

### Tokens
- **Access Tokens:** one counter per player, starting at `0` for the game (not per round).
- **Tokens to win** by player count:

| Players | Tokens to win |
| :---: | :---: |
| 2 | 7 |
| 3 | 5 |
| 4 | 4 |
| 5 | 3 |

### Other state
- **Discard piles:** one per player, public, in play order, plus a global chronological discard log.
- **Set-aside cards:** one face-down card every round, plus 3 face-up cards in a 2-player game.
- **Markers per round:** `eliminated` (players out of the round), `protected` (Firewall), `backdoor_played_by`.

### Board layout
```text
Center (public):
  [The Repository (deck, face-down)]   [Set aside: 1 face-down, + 3 face-up if 2 players]
  [Discard history, grouped per player]

Players:
  P1: [Hand: 1 card (2 on own turn), hidden]  [Discards (public)]  [Tokens n/target]  [Shield?]  [Eliminated?]
  P2: ...
```

---

## 3. Setup
Performed at the start of the game and again at the start of every round.
1. Build the 21-card deck and shuffle it.
2. Set aside the top card **face-down** (nobody sees it).
3. **2 players only:** set aside the next 3 cards **face-up** (public).
4. Deal **1 card** to each player.
5. Clear the round markers: nobody is eliminated or protected, no Backdoor has been played, all discard piles are empty.
6. The first player draws 1 card from the deck, so they hold 2 cards and are ready to play.
7. **First player:** in round 1 the first seat (after the room's first-move policy, section 9). In later rounds the winner of the previous round goes first. Seat order does not change between rounds.

Cards left in the deck when the first player is ready to act:

| Players | Face-down | Face-up | Dealt | First draw | Deck |
| :---: | :---: | :---: | :---: | :---: | :---: |
| 2 | 1 | 3 | 2 | 1 | 14 |
| 3 | 1 | 0 | 3 | 1 | 16 |
| 4 | 1 | 0 | 4 | 1 | 15 |
| 5 | 1 | 0 | 5 | 1 | 14 |

---

## 4. Turn or round flow
A turn is: **draw, then play exactly 1 card**.
1. At the start of a turn the active player holds 2 cards. The first player of a round already drew in setup; every later player draws when the turn passes to them.
2. The active player plays 1 of the 2 cards (section 5). The card goes face-up to their discard pile and its effect resolves.
3. The remaining card stays in hand.
4. Turn passing (done by the engine):
   - If **1 or 0 players** remain in the round, the round ends immediately.
   - Otherwise the turn goes to the next **non-eliminated** player in seat order.
   - The next player's **Firewall protection ends** now (it lasts until the start of their own next turn).
   - The next player draws 1 card if they hold fewer than 2. If the deck is **empty**, the round ends instead (section 8).
5. **Debugger** is the one card that does not pass the turn immediately: the player must first make a second move to resolve it (section 6).

---

## 5. Legal actions
All moves are "play a card". The payload names the `card` and, where needed, `target_player_id` and `guess`.

1. **General rules**
   - Only the active player may play, and only a card currently in their hand.
   - An eliminated player cannot play.
   - **Encrypted Key rule:** if the hand holds Encrypted Key together with Swap or Reboot, the player **must** play the Encrypted Key; any other card is illegal.
   - While a Debugger is pending (section 6), the only legal move is the Debugger resolution.
2. **Targeting rules** (Ping, Sniffer, Buffer Overflow, Swap)
   - The target must be another player, not eliminated and not protected by a Firewall. Targeting yourself is illegal.
   - **A target is mandatory while one exists:** if at least one other player is neither eliminated nor protected, the card must name one of them; playing it without a target is rejected.
   - Only when no valid target exists (every opponent is protected or eliminated) is the card played with **no target** and **no effect**. The game UI and the bots offer exactly these choices.
3. **Ping:** a target and a `guess` are required whenever a valid target exists. The guess can be any card except Ping.
4. **Reboot:** the target may be any non-eliminated player, **including yourself**. An empty target means yourself. Other players must not be protected (your own Firewall does not stop you from targeting yourself).
5. **Backdoor, Firewall, Encrypted Key, Root, Debugger:** no target.
6. **Debugger resolution:** see section 6.
7. **Timeout move (platform only):** `penalty_lose`, issued by the turn timer, is always accepted, in any phase and for the player whose turn it is. The engine refuses it from a player: only a move the turn timer submits is accepted, so nobody can eliminate themselves on demand (for example to see a Debugger's draws and then forfeit). Bots never offer it (section 9).

---

## 6. Special elements and effects
Every played card first goes to the player's discard pile, then its effect resolves. Hands below mean the single card a player still holds.

- **Backdoor (0):** no direct effect. The player is recorded as having played a Backdoor this round (bonus in section 7).
- **Ping (1):** if the target's card equals the named card, the target is eliminated. A wrong guess changes nothing. Ping with no valid target does nothing.
- **Sniffer (2):** the actor privately learns the target's card. Only the actor receives the reveal; it is cleared by the next standard (non-Debugger-resolution) move. The client keeps it in a dialog (`RevealDialog`) until the player closes it, so a fast next move (a bot's, a second later) does not take it away.
- **Buffer Overflow (3):** compare the actor's remaining card with the target's card. The lower value is eliminated. A tie eliminates nobody.
- **Firewall (4):** the player becomes protected. Protected players cannot be targeted by Ping, Sniffer, Buffer Overflow, Reboot (by others) or Swap. Protection ends when that player's next turn begins.
- **Reboot (5):** the target discards their card (it goes to their discard pile, face-up) and draws a replacement.
  - If the discarded card is **Root**, the target is eliminated and draws nothing.
  - If the deck is empty, the target takes the **face-down set-aside card** instead.
  - If the target had no card in hand, nothing happens.
  - Targeting yourself discards your remaining card and draws a new one.
- **Debugger (6):** the player draws up to **2** cards from the deck. They choose from their remaining card plus the drawn cards (up to 3 choices). They keep **1** and return **all the others** to the bottom of the deck in the order given: each returned card is placed under the previous one, so the **last** card listed ends at the very bottom and the first sits just above it. The Debugger dialog numbers the returned cards in that order and its hint says so ("card 2 ends at the very bottom of the Repository, card 1 just above it"). The choices are visible only to the active player.
  - **Short deck:** if fewer than 2 cards remain, fewer are drawn and fewer are returned. With 1 card left there are 2 choices and exactly 1 card returns. With an empty deck there is 1 choice (the player's own card), they keep it and return nothing.
  - The returned cards must be exactly the choices minus the kept card, counting copies, so a duplicated card cannot be kept and returned at once.
  - The turn passes only after the resolution move.
  - **Timeout while pending:** if the turn timer runs out before the player resolves, the Debugger is settled as if they kept their own card: the drawn cards return to the bottom of the deck in the order they were drawn, then the player is eliminated and their own card is discarded face-up like any eliminated hand (a Backdoor counts, section 7). The drawn cards are never revealed. The next player takes a normal turn.
- **Swap (7):** the actor and the target exchange their remaining cards.
- **Encrypted Key (8):** no effect. Forced when held with Swap or Reboot (section 5). The card text in the UI states the same rule: "Must be played if you also hold REBOOT or SWAP."
- **Root (9):** playing it eliminates you. It also eliminates you if it is discarded by a Reboot. A Root that goes to the discard pile because you were eliminated for another reason changes nothing.

**Elimination:** an eliminated player's remaining card is discarded face-up, they take no more turns in the round and cannot be targeted. A Backdoor discarded because of elimination counts as a Backdoor played (section 7). They rejoin at the start of the next round.

---

## 7. Evaluation and resolution
A round ends when either condition is met:
- **Last player standing:** only 1 player is not eliminated. That player wins the round.
- **Empty deck:** when a turn passes to a player and the deck has no card for them to draw. The surviving players compare their single hand card; the **highest value wins**. A tie is broken by the **higher total value of the player's discard pile**. If still tied, the player earlier in seat order wins.

At round end:
1. **Backdoor bonus:** if **exactly one** player played or discarded a Backdoor this round, that player gains **+1 token**, even if they were eliminated or lost the round. If two or more players did, nobody gets it.
2. **Round winner:** the winner gains **+1 token**.
3. The game-over check runs (section 8). If the game continues, a new round is dealt with the round winner going first.

A Backdoor counts only when it was **played** or **discarded by elimination**. A Backdoor discarded by someone else's Reboot does not count.

---

## 8. End of game and scoring
- Scoring is tokens only. Rounds themselves carry no points.
- **Victory:** the game ends as soon as a player has at least the tokens-to-win target for the player count (section 2). That player is the winner.
- **Shared goal:** if two players reach the target in the same round (the Backdoor bonus holder and the round winner), the one with **more tokens** wins the match. If they are tied on tokens, the **round winner** wins. Seat order is not used to choose between the players who reached the goal (it only breaks a full empty-deck tie for the round win, section 7).
- A game result with no winner (a draw) is handled by the engine but cannot be reached in normal play.
- There is no separate round-over phase: the engine moves straight from a finished round to the next deal or to `game_over`. The state phases are `playing`, `debugger_pending` and `game_over`. Clients detect a finished round from the round number and `round_winner_id`.

---

## 9. Game modes and variants/settings
- **Player count:** room setting `player_count`, integer 2 to 5, default 2. It drives the 2-player face-up set-aside variant and the token goal.
- **Common room settings** (shared by every game): `room_visibility` (public or private), `allow_spectators` (no or yes), `first_mover_policy`, `first_mover_seat`, `rematch_first_mover_policy`. The first-mover choice only decides who sits first in round 1; the engine itself always starts with the first seat of the list it receives.
- **Turn timer and penalties:** the platform's timeout penalty applies, but Root Access ignores the `lose_turn` and `lose_game` distinction: **in both cases the player who timed out is eliminated from the current round** (not from the game). The game continues; if only 1 player remains the round ends. A timeout while the player's own Debugger is pending settles that Debugger first (section 6), so the next player never inherits it.
- No other modes or variants exist in code.

---

## 10. Edge cases and FAQ
1. **Can I play Ping when every opponent is protected or eliminated?** Yes, with no target; it has no effect.
2. **Can I play a card that needs a target without naming one while a valid target exists?** No. The move is rejected; you must pick a valid opponent. Only when every opponent is protected or eliminated is the card played without a target, with no effect.
3. **What if I hold Encrypted Key and Root?** No forced play; the Encrypted Key rule applies only to Swap or Reboot.
4. **What if my Reboot targets a player holding Root?** They discard it and are eliminated.
5. **What if Reboot hits a player and the deck is empty?** The target takes the face-down set-aside card.
6. **Does Firewall protect me from my own Reboot?** Yes, you can still target yourself.
7. **Is a Backdoor discarded by an opponent's Reboot a Backdoor played?** No, only a played Backdoor or one discarded through elimination counts.
8. **Debugger on a nearly empty deck?** Fewer cards are drawn and fewer returned (section 6).
9. **Do I draw if the deck is empty on my turn?** No; the round ends instead and the highest card wins.
10. **Who sees a Sniffer result?** Only the player who played the Sniffer.
11. **How are hands shown to spectators?** Hands are empty for spectators; only hand sizes are visible (section 11).
12. **Who wins if the Backdoor bonus and the round win both reach the token goal in the same round?** The player with more tokens; if tied, the round winner (section 8).
13. **What if my turn timer runs out while my Debugger is pending?** The Debugger is settled as if you kept your own card, the drawn cards go back under the deck unseen, and you are eliminated from the round (section 6).

---

## 11. Implementation notes and open questions
How the code handles views and bots. These describe current behaviour; they are not rules questions.

### Hidden information and views
1. **Spectators:** see no hand, no deck order, no face-down card and no private reveals. They get hand sizes (`hand_counts`) and the deck size (`deck_count`) like players.
2. **What each player sees:** their own hand, the choices of their own pending Debugger, the Sniffer result they requested, hand sizes, deck size, discards, tokens and the latest play (`last_play`: round, position in that round's discard order, player, card, target and a Ping's guess, which the table shows beside the guesser's seat for ten seconds, kept across the round change; it is said at the table, so it is public). The deck order, the set-aside face-down card and the deal secret are hidden from everyone, because a client could rebuild every hand from them by elimination.
3. **Debugger moves:** the kept card and the two returned cards of a Debugger resolution are removed from the move shown to every viewer except the mover.

### Bots
4. **IS-MCTS adapter:** bots search with information-set MCTS. Before each search the hidden state is re-sampled (determinization) from public information only: the bot's own hand, all discard piles, the face-up set-aside cards and, for the active bot, its own Debugger choices. The unknown pool is the 21-card composition minus those cards. It refills each active opponent's hand to its public size, then the deck to its public length, and the card left over becomes the face-down set-aside card. The deal secret is replaced so rollouts into later rounds deal random cards. The bot reads the filtered state, the same one a player sees.
   - **Memory:** a profile's `Forgetting` (0.5 in `easy`, 0 in the other built-in profiles; the benchmark's `memory` is 1 - Forgetting) leaves each discarded card out of the visible cards with that probability, drawn afresh for every sampled world. The card stays in its discard pile but may also be dealt to an opponent's hand, the deck or the set-aside slot, so the bot plays as if it had not noticed it.
5. **Profiles:** `easy`, `medium`, `hard` and `aggressive` differ in search budget, move temperature, memory, tilt and style (docs/architecture.md, "Bot profiles"); harder profiles beat easier ones in a tournament test.
   - **Personality weights:** Aggressiveness and RiskAversion only shape rollouts; the search tree, the move list and the evaluation ignore them. A personality with either weight above zero (every built-in profile) makes rollouts epsilon-greedy: 30% of rollout moves are random, the rest take the best-scoring move. Aggressiveness raises the score of every move with a target (+0.5 at 1.0) and lowers targetless plays (-0.3). RiskAversion raises Firewall (+0.4) and lowers Encrypted Key (-0.4). The rollout plays every seat with the bot's own weights, so an aggressive bot also expects aggressive opponents. Zero personality gives uniform random rollouts.
   - **Final move choice:** a profile's Temperature and StyleMargin apply after the search (docs/architecture.md, "Room bots"); `easy` and `medium` use a temperature and only `aggressive` a style margin (values in docs/architecture.md, "Bot profiles"). For style a play that targets an opponent is an attack (Reboot on oneself is not); Buffer Overflow is the risky play (1), a Ping guess, Swap and Encrypted Key are gambles (0.5), and the rest, Firewall included, are safe (0).
6. **Evaluation:** a terminal state scores 1 (win), 0 (loss) or 0.5 (draw). Otherwise the score combines token progress (up to 0.7), a survival bonus (0.1) and the value of the best card in hand (up to 0.2).
7. **Bot legal moves:** Ping offers every non-Ping guess for every valid target; with no valid target, the card is played without target. A targeted card is never offered without a target while a target exists, matching the engine rule (section 5).

### Open questions
None at present. Every rules question raised while documenting the game has been decided and implemented in the sections above.

---

## 12. Localization
Code, identifiers and this document use the English names. The Spanish UI keeps the English game and card names: Root Access, Backdoor, Ping, Sniffer, Buffer Overflow, Firewall, Reboot, Debugger, Swap, Encrypted Key and Root (shown in capitals such as ENCRYPTED_KEY). The deck is "the Repository" in English and "Repository" in Spanish. Tokens are "Access Tokens" in both. The Spanish strings are: "Ronda" (Round), "Mazo" (Deck), "Tu mano" (Your hand), "Apartadas" (Set aside), "Protegido" (Protected), "Eliminado" (Eliminated), "Descartes" (Discards), "Historial de descartes" (Discard history), "Bonus de Backdoor" (Backdoor bonus), "Objetivo" (Objective), "Turnos" (Turn flow), "Condiciones de victoria" (Win conditions), "Referencia de cartas" (Card reference) and "Reglas especiales" (Special rules). The Spanish UI uses the voseo ("Elegí un jugador en la mesa", "Jugá una carta").

The rules panel is fully translated: its section texts, the tokens-to-win table ("Jugadores", "Tokens para ganar") and the card reference table (column headers and each card's effect, under `rootaccess.cardEffects`) come from the locale files. The card faces print the same `rootaccess.cardEffects` text in the player's language, always in full: the face is laid out in card units and the rules text shrinks to fit at any card size (only the explicit `compact` thumbnail variant leaves it out). The emblem names (`rootaccess.emblems`), the Sniffer reveal and the round summary are translated too; card names stay in English capitals everywhere. The tokens-to-win target comes from the game state (`tokens_to_win`); the client keeps one copy of the table (`tokens.ts`) for the rules panel and the lobby preview. A test (`src/games/__tests__/localeKeys.test.ts`) checks that every key the game's components pass to `t()` exists in both the English and Spanish locales.
