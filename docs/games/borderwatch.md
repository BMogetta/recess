# Game Rules Document: Borderwatch

## 1. Overview
- **Player count:** 2 players (no teams).
- **Typical duration:** 15-25 minutes.
- **Turn structure type:** Alternating turns.
- **Hidden information:**
  - Each player can see **their own hand**, all **cards deployed on the board** (both sides), all **discarded cards** (face-up), and all **secured Border Post markers**.
  - Players **cannot** see the opponent's hand or the face-down cards remaining in the **Troop Deck** or **Order Deck**.
- **Randomness:** Two independently shuffled decks (Troop Deck and Order Deck). Draw order is determined solely by the shuffle at setup (except when `ORD_SCOUT` returns cards to the top of a deck).

---

## 2. Components (exact counts)

### Base Deck (Troop Cards)
- **54 cards total:** Values `1` to `9` across `6` distinct factions (colors).
- Exact distribution: 1 copy of each `(faction, value)` pair (`6 x 9 = 54`).
- **Factions:**
  1. `CRIMSON` (Heavy Infantry: Shield/Sword)
  2. `SAPPHIRE` (Archers: Bow)
  3. `EMERALD` (Rangers: Dagger/Cloak)
  4. `AMBER` (Cavalry: Lance/Helm)
  5. `PURPLE` (Arcanists: Rune/Staff)
  6. `SLATE` (Sappers: Axe/Hammer)

Card ids are `<FACTION>_<value>`, for example `CRIMSON_5`.

### Board & Markers
- **9 Border Post Markers:** Numbered `1` to `9` in a single straight line (central row). Each marker can be in one of three states: `Contested`, `Secured by Player A`, or `Secured by Player B`.
- **Player Sides:** Each Border Post has a `Side A` and a `Side B`. By default, each side has a capacity of **3 cards** (expandable to **4 cards** by `ORD_TRENCH`).

### Special Components (Order Cards: 10 cards total)

| id | name | quantity | type | attributes | effect summary (full effect in section 6) |
| :--- | :--- | :---: | :--- | :--- | :--- |
| `ORD_CHAMPION` | Guard Champion | 2 | Wild Troop | Faction: any, Value: 1-9 | Acts as any single Troop card. Max 1 per player in play/secured. |
| `ORD_VANGUARD` | Vanguard | 1 | Wild Troop | Faction: any, Value: 7 | Acts as a `7` of any faction. |
| `ORD_SQUIRE` | Squire | 1 | Wild Troop | Faction: any, Value: 1, 2, or 3 | Acts as a `1`, `2`, or `3` of any faction. |
| `ORD_BLIZZARD` | Blizzard | 1 | Weather / Terrain | Post Modifier | Placed on a contested Post. Ignores formation ranks; sum only (Brute Force). |
| `ORD_TRENCH` | Trench | 1 | Weather / Terrain | Post Modifier | Placed on a contested Post. Raises capacity from 3 to 4 cards on both sides. |
| `ORD_SCOUT` | Scout Report | 1 | Maneuver | Tactical Action | Draw 3 cards from any mix of decks, then return 2 cards from hand to the top of their matching decks. |
| `ORD_REDEPLOY` | Redeploy | 1 | Maneuver | Tactical Action | Move one of your played cards from a contested Post to another open contested Post, or discard it. |
| `ORD_AMBUSH` | Ambush | 1 | Maneuver | Tactical Action | Permanently discard one opponent card from a contested Post. |
| `ORD_DEFECTOR` | Defector | 1 | Maneuver | Tactical Action | Steal one opponent **Troop** card from a contested Post and place it on your side of another open contested Post. |

### Board Layout (ASCII Map)
```text
Player B Side:  [ ] [ ] [ ]   [ ] [ ] [ ]   ...   [ ] [ ] [ ]
Central Row:     (Post 1)      (Post 2)     ...    (Post 9)
Player A Side:  [ ] [ ] [ ]   [ ] [ ] [ ]   ...   [ ] [ ] [ ]
```
- **Adjacency:** Post `i` is adjacent to `i-1` (if `i > 1`) and `i+1` (if `i < 9`).

---

## 3. Setup
1. Place the 9 **Border Post Markers** (`1` to `9`) in a single row between Player A and Player B. All start `Contested`.
2. Shuffle the 54 **Troop Cards** and place them face-down as the **Troop Deck**.
3. Shuffle the 10 **Order Cards** and place them face-down as the **Order Deck** (used in **Orders Mode**; omit in **Base Mode**).
4. **Starting hand size:**
   - **Base Mode:** Deal **6** Troop Cards to each player.
   - **Orders Mode:** Deal **7** Troop Cards to each player.
5. **First player selection:** Choose randomly (coin flip or engine RNG).

---

## 4. Turn or round flow
Each turn follows these phases in strict order:

1. **Claim Phase (Optional, Start of Turn):**
   - You may secure one or more `Contested` Border Posts where you meet the claim conditions (Section 7).
   - *Note:* You cannot claim a Border Post *after* playing a card on the same turn; you must wait until the start of your next turn.
2. **Play Phase (Mandatory, if able):**
   - Play **1 card** from your hand (either a **Troop Card** or an **Order Card**).
   - If you have **no legal plays** (e.g., all your sides on contested Posts are full and you have no legal Maneuver/Weather cards, or your hand is empty), you must **pass** this phase.
3. **Draw Phase (Mandatory, if deck not empty):**
   - If you played a card (other than `ORD_SCOUT`) and at least one deck is non-empty, draw **1 card** from either the **Troop Deck** or the **Order Deck**.
   - If both decks are empty, skip the draw phase.
   - *Hand size limit:* Never exceeds starting hand size (6 in Base Mode, 7 in Orders Mode), except temporarily while resolving `ORD_SCOUT`.
4. **End of Turn / Win Check:**
   - Pass turn to the opponent.

---

## 5. Legal actions
- **Play Troop Card:**
  - *Precondition:* Choose a `Contested` Border Post where your side has fewer cards than its current capacity (`3`, or `4` with `ORD_TRENCH`).
  - *Effect:* Place the card face-up on your side of that Post. Record the turn/timestamp if this fills your final slot (used for tie-breaking).
  - *Revealed info:* Card faction and value are visible to both players.
- **Play Order Card:**
  - *Precondition:* You have played **no more** Order Cards than your opponent so far (`my_orders_played <= opp_orders_played`), plus any card-specific precondition in Section 6.
  - *Effect:* Execute the card's specific effect (Section 6). Increment `my_orders_played` by 1.
  - *Revealed info:* Card and its effect are visible to both players.
- **Claim Border Post:**
  - *Precondition:* Post is `Contested`, your side is **full**, and you meet the victory condition for that Post (Section 7).
  - *Effect:* Mark Post as `Secured` by you. Cards on that Post are permanently locked for the rest of the game.
- **Draw Card:**
  - *Precondition:* At least one deck has cards remaining.
  - *Effect:* Take the top card from your chosen deck into your hand (hidden from opponent).

---

## 6. Special elements and effects
- **Global Order Card Play Limit:** At any point in the game, you may only play an Order Card if `my_orders_played <= opp_orders_played`.
  - At game start both counters are `0`, so a player may play 1 Order Card; afterward they cannot play another until the opponent plays one.
- **Wild Troop Cards (`ORD_CHAMPION`, `ORD_VANGUARD`, `ORD_SQUIRE`):**
  - Placed onto your side of a `Contested` Border Post just like a Troop Card (occupies 1 slot).
  - You do **not** declare their faction/value when played. Their optimal `(faction, value)` assignment is evaluated automatically when checking a claim.
  - **Champion Limit:** A player can have **at most 1** `ORD_CHAMPION` in play/secured across the entire game. If you already played one (on a contested or secured Post), the second copy cannot be played.
- **`ORD_BLIZZARD` (Blizzard):**
  - Placed on the Border Post Marker itself (does not occupy a Troop slot).
  - Effect: Disables all formation tiers. Only the **total sum of card values** (Brute Force) counts on that Post.
- **`ORD_TRENCH` (Trench):**
  - Placed on the Border Post Marker itself (does not occupy a Troop slot).
  - Effect: Increases the required number of cards per side on that Post from `3` to `4`.
  - `ORD_BLIZZARD` and `ORD_TRENCH` may both be attached to the same Border Post simultaneously.
- **`ORD_SCOUT` (Scout Report):**
  - Draw **3 cards** total (or as many as remain if fewer than 3 exist across both decks), choosing any mix from the Troop Deck and/or Order Deck.
  - Then choose **2 cards** from your hand and place them face-down on top of their **matching** decks (Troop cards to Troop Deck, Order cards to Order Deck) in any order.
  - Discard `ORD_SCOUT` face-up.
  - *Draw Phase Interaction:* Skip the normal Draw Phase for this turn.
- **`ORD_REDEPLOY` (Redeploy):**
  - Choose one card (Troop or Wild Troop) on **your side** of a `Contested` Border Post.
  - Either move it to your side of a **different** `Contested` Border Post that has an open slot, **or** discard it permanently face-up.
  - Discard `ORD_REDEPLOY` face-up.
- **`ORD_AMBUSH` (Ambush):**
  - Choose one card (Troop or Wild Troop) on the **opponent's side** of a `Contested` Border Post and discard it permanently face-up.
  - Discard `ORD_AMBUSH` face-up.
- **`ORD_DEFECTOR` (Defector):**
  - Choose one **Troop Card** (cannot target Wild Troop Order cards) on the **opponent's side** of a `Contested` Border Post.
  - Move it to **your side** of a **different** `Contested` Border Post that has an open slot.
  - Discard `ORD_DEFECTOR` face-up.

---

## 7. Evaluation and resolution

### Formation Rankings (Standard 3-card Post, strongest to weakest)
1. **Royal Phalanx (Color Run):** Same faction, consecutive values (e.g., `CRIMSON 4, CRIMSON 5, CRIMSON 6`).
2. **Veteran Trio (Three of a Kind):** All cards have the same value (e.g., `CRIMSON 7, SAPPHIRE 7, EMERALD 7`).
3. **Single Banner (Color Group):** Same faction, non-consecutive values (e.g., `SAPPHIRE 2, SAPPHIRE 5, SAPPHIRE 8`).
4. **Mixed Squad (Run):** Consecutive values, mixed factions (e.g., `CRIMSON 3, EMERALD 4, SAPPHIRE 5`).
5. **Brute Force (Sum Only):** None of the above; ranked by total sum (e.g., `CRIMSON 1, SAPPHIRE 4, EMERALD 9 = 14`).

*(If `ORD_TRENCH` is on the Post, the exact same 5 tiers apply using **4 cards** instead of 3.)*
*(If `ORD_BLIZZARD` is on the Post, **all** formations are treated as Tier 5: **Brute Force**.)*

### Tie-Breakers
1. Higher **Formation Tier** wins.
2. Within the same tier, higher **total sum of card values** wins.
   - *Example:* `CRIMSON 5-6-7` (sum `18`) beats `SAPPHIRE 2-3-4` (sum `9`).
3. If both tier and sum are tied, the player who **filled their final slot on that Post first** wins.

### Claiming Conditions (Both Modes)
- **Both sides full:** Compare the two formations using the rules above. Whoever wins may claim the Border Post at the start of their turn.
- **Provable in advance (Opponent side not full, Option A):**
  - You may claim a `Contested` Border Post if your side is **full** and **no possible combination of publicly unplayed Troop Cards** (cards not yet played or discarded on the board) can fill the opponent's remaining slots to produce a formation that strictly beats or ties yours.
  - **Public information only:** You may **not** exclude cards hidden in your own hand from the pool of available Troop Cards.
  - **Order Mode handling:** For the provable-in-advance check, evaluate strictly against the remaining publicly unplayed **Troop Cards** (unplayed Wild Order cards in the deck/opponent's hand are **not** considered in the proof calculation).
  - *Worked example:* You have `CRIMSON 9-8-7` (Royal Phalanx, sum `24`). Even if the opponent has 1 slot left, no publicly unplayed Troop Cards can form a stronger or equal Royal Phalanx (since 9 is the max value and `CRIMSON 9-8-7` is already played). You may claim the Post at the start of your turn.

---

## 8. End of game and scoring
- **Immediate Win Conditions** (checked whenever a Border Post is secured):
  1. **Adjacent Line:** A player secures **3 adjacent Border Posts** (e.g., Posts `2, 3, 4`).
  2. **Majority Control:** A player secures **5 Border Posts total** (any positions).
- No numeric score beyond the win condition. Draws are not possible under standard rules.

---

## 9. Game modes and variants
- **Base Mode (Classic):**
  - Remove all 10 Order Cards and the Order Deck.
  - Starting hand size is **6** Troop Cards.
  - No `ORD_BLIZZARD`, `ORD_TRENCH`, Wild Troops, or Maneuver cards.
- **Orders Mode (Full / Tactics):**
  - Includes all 10 Order Cards in a separate deck.
  - Starting hand size is **7** Troop Cards.
  - Applies the global Order Card play limit (`my_orders_played <= opp_orders_played`).
  - Provable-in-advance claims remain active using the exact Troop-card rule defined in Section 7.

The room owner picks the mode with the `game_mode` room setting (`base` or `orders`, default `base`).

---

## 10. Edge cases and FAQ
1. **Can I play `ORD_SCOUT` if the decks only have 2 cards remaining total?**
   - Yes. Draw as many as available (up to 3), then return 2 cards from your hand to their matching decks.
2. **What happens if I have `ORD_DEFECTOR` or `ORD_REDEPLOY` and all my contested Posts are full?**
   - `ORD_REDEPLOY` is still legal because you may choose to **discard** the card instead of moving it. `ORD_DEFECTOR` is **not** legal if you have no open slot on a different contested Post.
3. **If a player has filled their side on a Post and the opponent uses `ORD_AMBUSH` on it before the Post is claimed, is it still "full"?**
   - No. The player now has fewer than 3 (or 4) cards again and loses their "filled first" timestamp until they fill the final slot again.
4. **Can `ORD_BLIZZARD` or `ORD_TRENCH` be removed by `ORD_AMBUSH` or `ORD_REDEPLOY`?**
   - No. Those Maneuvers only target cards placed on a player's **side**, not Weather/Terrain Modifiers placed on the Post Marker.
5. **If I secure a Post with `ORD_CHAMPION` on it, can I play the second `ORD_CHAMPION` on another Post?**
   - No. Each player is limited to 1 `ORD_CHAMPION` across the entire game (both contested and secured Posts).

---

## 11. Open questions
The original text left no questions open, but the implementation needed the readings below where it allows more than one, or where the platform needs a rule the table does not. Each one is the most literal reading; please confirm or correct.

1. **One turn, several moves:** a turn is a sequence of moves: any number of claims, then one play (or a pass), then the draw. The draw is automatic when only one deck has cards, which is always the case in Base Mode. Scout Report draws are taken one at a time, choosing the deck each time, and are also automatic when only one deck has cards.
2. **Ties in provable claims (section 7):** a completion that would tie the claimant blocks the claim, as written, even though the claimant filled first and would win that tie once both sides are full. Only the both-sides-full comparison uses the first-to-fill tie-breaker.
3. **The proof pool (section 7):** every Troop card that is not on a side of any post (contested or secured) and not in the discard pile: cards in both hands and in the Troop Deck all count as available. Wild Troops already on the opponent's side are part of its formation and take their best assignment; unplayed Wild Troops are ignored. When the pool has fewer cards than the opponent's open slots, no completion exists and the claim succeeds.
4. **Wild assignment (section 6):** a Wild Troop may become any `(faction, value)` its card allows, except an identity already on the same side (each Troop card exists once). It may copy a card that sits elsewhere.
5. **Champion limit (section 6, FAQ 5):** read as "across the entire game": once a player has played a Guard Champion, the second copy stays unplayable for them even if the first one is later discarded by Ambush or Redeploy.
6. **Trench on a full side:** a 3-card side on a post that receives the Trench is no longer full and loses its fill timestamp (as with FAQ 3); the first side to reach 4 cards gets the new timestamp.
7. **Scout Report returns (section 6):** any cards in hand may go back, not only the drawn ones. Exactly `min(2, hand size)` cards are returned. In the move, the first card listed ends on top of its deck. Which deck each returned card went to is public (the deck counts show it); the cards are not. Scout Report is legal even with both decks empty.
8. **Order cards in hand:** how many Order cards each player holds is public, because every draw names its deck. The game shows it, and the bot uses it.
9. **Stalemate (engine safeguard):** if both players pass in consecutive turns, nobody can play again. Every claimable post is then secured (the player to move first), the win conditions are checked, and otherwise the player with more secured posts wins. Equal counts end in a draw. This only happens when neither player has a legal play left, so section 8's "no draws" holds for every game that can still progress.
10. **Turn timer:** the platform timeout penalty applies. `lose_turn` finishes the turn with default choices: no play at the start of the turn (counted as a pass for the stalemate rule when no play was legal), the Troop Deck for a pending draw, the Troop Deck for the remaining Scout Report draws and the last two drawn cards go back where they came from. `lose_game` forfeits the game. Borderwatch runs with `lose_game`: a player who lets the turn timer expire loses, and the opponent wins by forfeit. The timer range is 10 to 120 seconds, 30 by default.
11. **First player (section 3.5):** decided by the room's first-move setting, whose default is random.
12. **Claimability display:** whether a post can be claimed right now depends only on public information, so the server computes it after every move and both players (and spectators) see it.
13. **Secured posts:** terrain cards and Maneuvers can only target contested posts; a secured post is locked, including its terrain.
14. **Move payloads** number posts `0` to `8` (post 1 is `0`).

---

## 12. Bots
Bots search with information-set MCTS. The `easy`, `medium`, `hard` and `aggressive` profiles differ in search budget and move temperature, which is what sets their strength (a tournament test checks harder profiles win), and in memory, tilt and style (docs/architecture.md, "Bot profiles").

**Memory.** A profile's `Forgetting` (0.5 in `easy`, 0 in the other built-in profiles; the benchmark's `memory` is 1 - Forgetting) is the chance, drawn afresh per sampled world, that the bot forgets each card on the board or in the discard pile when it works out what is still unseen (the card stays where it is but may also be dealt to the opponent's hand or a deck), and each deck's Scout Report tops as a whole (that deck is then shuffled in full). Hand sizes, the opponent's Order card count and deck sizes stay exact. In that world the forgotten Troop cards also count as unplayed for the move heuristic, for the claims the bot offers itself and for the evaluation of unfinished positions, all of which work out which formations a side can still reach: the bot then misses claims that rest on a forgotten card and misjudges contested posts. The engine still validates every claim against the real board, so a forgetful bot only claims less, never illegally.

**Personality weights.** Aggressiveness and RiskAversion feed the move heuristic, which does two jobs: at the start of a turn it keeps only the best 12 plays, at most 3 per card in hand (and the best 6 Scout Report returns) for the search, and rollouts take its best move, or a random one 12% of the time. The weights therefore change which moves the search looks at, not only how rollouts play. The evaluation of a position ignores them. The heuristic scores every seat with the bot's own weights.

- **Aggressiveness** favours ambitious and Order play: placing a card that keeps a side on course for a Royal Phalanx (+0.4 at 1.0), spending Wild Troops (their penalty drops from 1.0 to 0.6), Blizzard and Trench, Scout Report, Ambush and Defector (+0.3 each), drawing from the Order Deck and keeping Order cards in hand when returning cards (+0.3 each). Placement, terrain and Ambush scores, personality terms included, are then scaled by how much the post matters (1.0 to 1.8, higher next to secured posts and in the centre).
- **RiskAversion** favours securing posts: completing a side that beats the opponent's full side (+1 at 1.0) or that no opponent completion can beat (+1.5), and it plays Scout Report less (-0.3).

**Final move choice.** A profile's Temperature and StyleMargin apply after the search (docs/architecture.md, "Room bots"); `easy` and `medium` use a temperature and only `aggressive` a style margin (values in docs/architecture.md, "Bot profiles"). For style the adapter rates each root move from the posts and the move alone: attack is 1 for Ambush and Defector and 0.5 for Blizzard and Trench; risk is the room left on the side after a placed card (0 when it completes the side, 0.67 when it opens an empty three-card side), 1 for a draw from the Order Deck and 0 from the Troop Deck, 0.5 for terrain, Scout Report and Maneuvers, and 0 for claims, returns and passes.

---

## 13. Localization
Code, identifiers and this document use the English names. The Spanish UI shows the original theme names: Border Post is "Puesto fronterizo", the Troop Deck and Order Deck are "Mazo de tropas" and "Mazo de órdenes", the formations are Falange Real (Royal Phalanx), Trío de Veteranos (Veteran Trio), Estandarte Único (Single Banner), Escuadrón Mixto (Mixed Squad) and Fuerza Bruta (Brute Force), and the Order cards are Campeón de la Guardia (Guard Champion), Vanguardia (Vanguard), Escudero (Squire), Ventisca (Blizzard), Barrizal (Trench), Informe de Explorador (Scout Report), Relevo (Redeploy), Emboscada (Ambush) and Desertor (Defector).

---

## 14. Card art
Heraldic. Every card is a record in `frontend/src/games/borderwatch/components/cardData.ts`, drawn by one face per kind:
- Troops: a pennant hangs from the top-left edge with the value and a small copy of the faction charge (the part that shows when cards cascade on a post), a heater shield shows the faction's arms, the faction name sits on a ribbon and the unit type below it.
- Each faction has its own field division and charge, so factions never differ by hue alone: Crimson per bend with a sword, Sapphire a chevron with a bow, Emerald per pale with a pine, Amber a fess with a horseshoe, Purple a saltire with a star, Slate quarterly with a hammer.
- Orders are sealed scrolls with notched corners: kind header, a wax seal with the order's own mark, the name, the effect and a "Sealed order" footer. Wild orders also hang a pennant with the values they stand for.
- Backs: the troop deck shows a lozenge-diapered field with a central diamond, the order deck a scroll closed with a watchtower seal.

## 14. Border Posts on the board
Each post marker is a watchtower on the border line, drawn from the post's state by `Watchtower.tsx` (from the `postView` record) with small primitives in `postParts.tsx`. Each state differs by shape or pattern, never by hue alone:
- **Contested, empty:** a dashed ruin with no flag.
- **Contested, cards on it:** a bare keep with crossed swords at the gate.
- **Claimable:** the claimant's flag drawn as a dashed outline, with chevrons on both flanks pointing at the claimant's side (down for the bottom player, up for the opponent). When the viewer can claim, the marker is the claim button.
- **Secured by the bottom player:** solid walls in the accent colour, a swallow-tailed pennant and the portcullis down.
- **Secured by the opponent:** hatched walls in the danger colour, a square banner, and the number on a plate.
- **Terrain:** Blizzard adds a snowflake badge (top left) and snowcaps, Trench a ditch badge (top right) and a moat, with the same glyphs as the order seals.

On compact tables the board column narrows; below 96px the drawing (its own `bw-post` size container) drops the portcullis, swords and snowcaps and draws the number, walls, flag and chevrons bolder, so every state still reads on a phone. Screen readers get each post's state, claimant and terrain from the post group's label and the marker's label; the hover or focus tooltip shows the same text.
