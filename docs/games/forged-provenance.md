# Game Rules Document: Forged Provenance

## 1. Overview
- **Player count:** 3 to 6 players (free for all, no teams).
- **Typical duration:** 15-30 minutes; one game is a series of short rounds.
- **Turn structure type:** Rounds. Each round opens with a simultaneous placement (every dealer places one crate at the same time), then turns go clockwise from the round's starting dealer through placement and bidding; the highest bidder then appraises alone.
- **Result:** one winner: the first dealer to earn a second Authentication Seal, or the last dealer left.
- **Setting:** a back-room antiquities auction house where dealers stack sealed crates and bluff their rivals into certifying a cursed fake.
- **Hidden information:**
  - Each dealer sees **their own crates** only: those in hand and those face down in their own stack.
  - Everyone sees, for every dealer: **crates owned**, **face-down crates in the stack**, **crates in hand** and **Authentication Seals**.
  - Every **bid and pass** is public, and so is every crate **revealed** during an appraisal.
  - **Which crate a dealer lost** is known only to that dealer, including when it was the Cursed Forgery, and stays secret after the game: the replay says only that a crate was lost.
- **Randomness:** the random crate loss is drawn on the server from the per-game deal secret stored in the game state (see "Deal randomness" in `docs/adding-a-game.md`), so the stored secret and the move log reproduce the game. Clients never see the secret, during or after the game.

---

## 2. Components (exact counts)

### Crates (per dealer: 4, identical backs)
| id | name | count | face |
| :--- | :--- | :---: | :--- |
| `relic` | Authentic Relic | 3 | an opened crate on straw holding an intact vessel, a tick, heavy solid frame |
| `forgery` | Cursed Forgery | 1 | a split crate: dashed frame, a jagged crack, the vessel crossed out |

- Face down, every crate is the same nailed crate with a wax seal.

### Dealer identities (cosmetic only, by seat)
| id | name | hue | emblem |
| :--- | :--- | :--- | :--- |
| `archivist` | Archivist | blue | open ledger |
| `restorer` | Restorer | green | brush |
| `broker` | Broker | yellow (amber) | balance |
| `smuggler` | Smuggler | red | lantern |
| `curator` | Curator | purple | vault key |
| `patron` | Patron | orange | coronet |

### Other state
- **Authentication Seal track:** one per dealer, 0 or 1 seal; the second seal wins.
- **Crates owned track:** four slots per dealer; a lost crate leaves a slashed empty slot, never saying which crate it was.

### Board layout
```text
Across the table: each rival: avatar, identity, crates owned, seals, role badges
Middle (the auction floor): every dealer's stack (face-down crates, count) and
                            the crates revealed from it this round
Own seat:          crates in hand (secret), own identity, crates owned, seals,
                   status line and the round's controls
```

---

## 3. Setup
1. Each dealer takes 3 Authentic Relics and 1 Cursed Forgery and keeps them secret.
2. A random dealer starts the first round (the room's first-mover policy, whose default is random).

---

## 4. Round flow
Eliminated dealers take no part in any phase.

### 4.1 Placement
1. **Opening:** every dealer secretly chooses one crate and places it face down at the same time. A placement is final once made; the crates are revealed to the table (as face-down crates) only when everyone has placed.
2. Then, starting with the round's starting dealer and going clockwise, each dealer either:
   - **Adds** another crate face down on top of their own stack, or
   - **Bids**: names how many crates they can reveal without finding a Cursed Forgery. The minimum bid is 1, the maximum the number of crates on the table.
3. A dealer with no crate left in hand must bid.
4. The first bid ends placement.

### 4.2 Bidding
1. Continuing clockwise from the first bidder, each dealer must raise the bid or pass.
2. A dealer who passes is out of the bidding for the round.
3. A bid equal to the number of crates on the table ends the bidding at once (also as the first bid).
4. Otherwise the bidding ends when all but one dealer have passed.
5. The highest bidder becomes the **appraiser**.

### 4.3 Appraisal
1. The appraiser reveals crates one at a time, always from the top of a stack.
2. They start with their own stack and must reveal all of it before any rival's. The server reveals the own stack at once, since it involves no choice.
3. Then they reveal the top crate of any rival's stack, switching between stacks freely.
4. The appraisal stops at once when a Cursed Forgery appears (failure) or when the crates revealed equal the bid (success).

---

## 5. Legal actions
| Phase | Who | Action | Payload |
| :--- | :--- | :--- | :--- |
| Opening | every live dealer, at the same time | Place one crate from the hand | `{"action":"place","tile":"relic"}` or `"forgery"` |
| Placement | the current dealer | Add a crate from the hand to the own stack | `{"action":"add","tile":"forgery"}` |
| Placement | the current dealer | Open the bidding | `{"action":"bid","amount":2}` |
| Bidding | the current dealer | Raise | `{"action":"bid","amount":3}` |
| Bidding | the current dealer | Pass | `{"action":"pass"}` |
| Appraisal | the appraiser | Reveal the top crate of a rival stack | `{"action":"reveal","owner":"<player>"}` |
| Discard | the appraiser, after their own Cursed Forgery | Lose a crate, secretly | `{"action":"discard","tile":"relic"}` |
| Choose starter | the appraiser eliminated by their own Cursed Forgery | Choose who starts the next round | `{"action":"choose_starter","player":"<player>"}` |

- The opening is an engine simultaneous phase (`engine.SimultaneousGame`): each placement is validated against the opening state, held by the server and applied, in seat order, only when the last live dealer has placed. See docs/engine/simultaneous-turns.md.
- The `tile` of a placement, an add and a discard is removed from the move shown to every viewer except the mover while the game runs.
- Bids range from 1 (or the current bid plus 1 when raising) to the number of crates on the table.

---

## 6. Results
- **Success:** the appraiser earns an Authentication Seal.
- **Failure:** the appraiser permanently loses one of their crates:
  - **Their own Cursed Forgery** stopped the appraisal: they secretly choose which crate to lose (a dialog only they see). With a single kind of crate left there is nothing to choose and it is lost at once.
  - **A rival's Cursed Forgery** stopped it: one of the appraiser's crates is lost at random, drawn on the server.
  - Only the appraiser learns which crate was lost; everyone else learns only that a crate was lost. Once the game is over nobody is told, the appraiser included. A crate lost at random is shown to its loser in a dialog that stays until they close it.
- Every other crate (stacked or revealed) returns to its owner's hand.
- A dealer with no crate left is **eliminated**.

---

## 7. Next starting dealer
- Normally the appraiser starts the next round.
- If a rival's Cursed Forgery eliminated the appraiser, the owner of that forgery starts.
- If their own Cursed Forgery eliminated the appraiser, they choose who starts (among the dealers still in).

---

## 8. End of game and scoring
The game ends immediately when either condition is met, and that dealer wins:
- **Seals:** a dealer earns their second Authentication Seal.
- **Last dealer:** only one dealer remains (after an elimination or after others left).

The platform records one winner (`engine.Result.WinnerID`); every other dealer loses, and dealers who left rank below them.

---

## 9. Game modes and variants/settings
One mode. The room's platform settings apply (first-mover policy, turn timer).

---

## 10. Edge cases and FAQ
1. **Can I keep bidding without my Cursed Forgery?** Yes. Nobody but you knows whether you still have it, and bluffing with it lost is part of the game.
2. **Can a bid reach the crates in my own stack only?** Yes. If the bid is not more than your own stack, the appraisal ends inside it.
3. **Can I place my Cursed Forgery and bid?** Yes, but you reveal your own stack first; if the forgery is within the bid you fail on it.
4. **What does an eliminated dealer do?** Nothing, except choose the next starting dealer when their own Cursed Forgery put them out.
5. **Turn timer:** whatever the room's timeout penalty, the timer plays a default for the phase: a crate at random from the hand in the opening and in a discard (a fixed choice would tell rivals what the dealer holds), the lowest bid (1) in placement, a pass in the bidding, the next rival stack clockwise with crates in an appraisal, and the next seat as the starter. There is no turn to skip, and a forfeit would end the game for every dealer.
6. **Leaving the table (surrender):** the dealer is out for good and their crates leave unseen. A dealer already eliminated changes nothing for the others. A round whose auction depended on them is called off and a new round starts: when they lead the bidding (the next seat starts), when the bid no longer fits on the table without their stack (the highest bidder starts), or during an appraisal (the appraiser starts, or the next seat if they were the appraiser). If they were the appraiser choosing a lost crate or a starter, the next seat starts the next round. If they were due to place or bid, the next seat goes on. If the bid now equals the crates on the table, the bidding ends and the appraisal starts. When one dealer is left, that dealer wins.

---

## 11. Implementation notes and open questions

### Rules decisions
1. **Simultaneous opening:** the opening is the platform's simultaneous phase. `SimultaneousPlayers` lists the live dealers who have not placed, in seat order; the state records each placement as it is applied at the reveal, so `ApplyMove` accepts the moves in any order the runtime sends them. A placement is final (the platform's commit rule); the UI asks for a crate and then a separate Place button.
2. **Own stack revealed by the server:** revealing the own stack involves no choice, so the move that makes a dealer the appraiser also reveals their stack, top first, stopping on a forgery or at the bid. Only rival reveals are moves.
3. **No choice, no dialog:** after the own Cursed Forgery, a dealer holding a single kind of crate (only the forgery, so one crate) loses it at once. This reveals nothing: their crates owned count is public.
4. **Random loss:** drawn from the hidden deal secret and the round, so the stored secret and the move log reproduce it; clients never receive the secret (see decision 10).
5. **Starter choice by an eliminated dealer:** the eliminated appraiser stays seated (`players` keeps eliminated dealers) and is the current player of the `choose_starter` phase.
6. **Identities:** seat order assigns them. Orange has no theme suit token, so the Patron's ink is a mix of the red and amber suit tokens; every identity also has its own emblem, so hue is never the only cue.

### Hidden information and views
7. **What each dealer sees:** their own hand and stack, every public count (crates owned, face-down stack sizes, hand sizes, seals), every bid and pass, every revealed crate, and which crate they lost themselves. Rival hands and stacks are empty in their view; `last_appraisal.lost_tile` is empty for everyone but that appraiser; the deal secret is dropped.
8. **Spectators** see only public information.
9. **Move payloads:** the `tile` of placements, adds and discards is removed for every viewer but the mover while the game runs. Validation errors never name a crate kind, and the game writes nothing to the server log.
10. **After the game:** finished sessions are public replays on the platform, which show every move and state in full, as for every game's hidden hands, except what the game redacts through `engine.FinishedRedactor` for every reader, players included: `last_appraisal.lost_tile` is empty, the deal secret is dropped, the hand and stack of a dealer who owns fewer than four crates are empty (they would show which crate is gone; the counts stay), and every `tile` is removed from move payloads (a discard names the lost crate, and a later placement would show which crate a dealer kept). Bids, passes, reveals and every public count stay, and the replay says "lost a crate" without which. The last live update a player received (the `game_over` event over the WebSocket) is still their own filtered view. The timer's opening picks of a dealer who still owns four crates show in the replay's stacks; they come from a 256-bit secret, so they tell nothing about the other random choices.

### Bots
11. **Policy, not search:** bots play a heuristic policy through `bot.Decider` on their own filtered view, so they never read a rival's crates.
    - **Reading the table:** a rival is assumed to still own their Cursed Forgery with probability crates owned / 4, and each of their stacked crates carries a share of that risk of at least 40% (`stackPrior`: a stacked crate is chosen, and a forgery on the table is how a dealer defends it). A rival who bid this round has to reveal their own stack first if they win, so their stack is read as cleaner (risk times 0.4).
    - **Success chance of a bid:** the bot's own stack is known exactly (any forgery within the bid is a sure failure); the rest is split greedily, crate by crate, over the rival stacks with the best next-crate odds.
    - **Placement:** opens the bidding when its own stack is clean and the bid it would make is at least 2 and its stack size (a little under its limit, to leave room); with its own forgery stacked it sometimes bids 1 or 2 as a bluff; otherwise it adds a crate, a relic unless it sets a trap.
    - **Bidding:** raises by one while the success chance stays over its threshold (lowered when the leader is one seal from winning); with its own forgery stacked it sometimes raises once as a bluff to push rivals into a bid they cannot make.
    - **Appraisal:** reveals the rival stack whose next crate is least likely to be a forgery.
    - **Lost crate:** keeps the forgery (loses a relic) at a rate set by Aggressiveness.
12. **Personality:** RiskAversion sets the success chance a bid or raise needs (40% at 0, 55% at 1). Aggressiveness sets the trap rate (placing the forgery when a relic would do, 35% to 45%), the bluff rate (4% to 10%) and how often the forgery is kept after an own failure (40% to 90%). A sweep at tables of three put the best play near a 47% threshold with few traps and bluffs, so the built-in profiles stay in that range and play at about the same strength; they differ in style. Search parameters, Temperature, StyleMargin, the memory axis and tilt do nothing in this game. The benchmark declares `aggressiveness` and `risk_aversion` and plays each pairing at tables of three (two seats one configuration, one seat the other, swapped in the mirror game).
13. **Strength:** one policy bot against two uniform random players wins 26 of 60 test games (a test requires at least 40%; a third is its share). In the benchmark (benchmarks/bots/README.md) the profiles rate about 60 to 100 points above the random anchor and below the greedy anchor (one move of lookahead over random playouts), which reads the round's immediate risk better. A lookahead over the policy's own playouts is the natural next step if the bots need to be stronger.

### Open questions
None.

---

## 12. Localization
Code, identifiers and this document use the English names. The Spanish UI calls the game "Procedencia Falsa", a crate a "caja", an Authentic Relic a "Reliquia Auténtica", the Cursed Forgery the "Falsificación Maldita", an Authentication Seal a "Sello de Autenticación", a dealer a "marchante" and the appraiser the "tasador". The identities are "Archivista", "Restauradora", "Corredor", "Contrabandista", "Curadora" and "Mecenas". The Spanish UI uses the voseo ("Colocá tu caja", "Subí o pasá").

## 13. Art
Back-room auction house, all original SVG. `Crate` draws a crate in three states from a lookup map: sealed (planks, a cross brace and a wax seal; the owner's own face-down crates carry a small corner tag, a dot for a relic and a cross for the forgery), relic (an opened crate on straw with an intact vessel and a tick, heavy solid frame) and forgery (a dashed frame, a jagged crack and the vessel crossed out). `CrateStack` draws a stack as the top crate over one offset edge per further crate, with a count badge, an empty stack as a slashed dashed outline, and the crates revealed this round face up beside it. `SealToken` draws an earned Authentication Seal as a wax rosette with a stamped ring and tick and an empty slot as a dashed ring; `SealTrack` holds two slots. `TileTrack` shows crates owned out of four, lost ones as slashed dashed slots. `Emblem` draws the six dealer emblems. The game lays no table material: the room's plain felt.
