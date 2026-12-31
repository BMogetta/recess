# Game Rules Document: Central Yard

## 1. Overview
- **Player count:** 2 players (no teams).
- **Typical duration:** 20–30 minutes (best of 3 rounds).
- **Turn structure type:** Alternating turns.
- **Hidden information:**
  - Each player can see **their own hand**, both players' **Bribed Guards (Favors) count** (cards placed in the Favors zone are face-up, so both players can see the count), the **5 open Market cards**, all **remaining Goods Token stacks** (values are face-up in descending order), all **discarded cards**, and **Respect Seals** won.
  - Players **cannot** see the opponent's hand, the face-down **Supply Deck**, or the exact values of **Bonus Tokens** (they are face-down until the end of the round, though the pile sizes and player counts of earned Bonus Tokens are visible).
- **Randomness:** Shuffled Supply Deck at the start of each round, and shuffled Bonus Token stacks (3-card, 4-card, and 5+-card tiers).

---

## 2. Components (exact counts)

### Supply Deck (55 cards total)
- **Expensive Goods (18 cards — min. sale size: 2):**
  - `GOOD_PHONE` (Phones / SIM cards): **6** cards
  - `GOOD_PILLS` (Painkillers / Pills): **6** cards
  - `GOOD_SHIV` (Homemade Weapons / Shivs): **6** cards
- **Basic Goods (26 cards — min. sale size: 1):**
  - `GOOD_CLOTHES` (Clothes / Sneakers): **8** cards
  - `GOOD_TEA` (Tea / Coffee): **8** cards
  - `GOOD_CIGS` (Cigarettes): **10** cards
- **Special / Utility Cards (11 cards):**
  - `UTIL_GUARD` (Bribed Guard / Favor): **11** cards

### Goods Tokens (38 tokens total, stacked descending top-to-bottom)
| id | goods type | count | values (top to bottom) |
| :--- | :--- | :---: | :--- |
| `TOK_PHONE` | Phones / SIM cards | 5 | `7, 7, 5, 5, 5` |
| `TOK_PILLS` | Painkillers / Pills | 5 | `6, 6, 5, 5, 5` |
| `TOK_SHIV` | Homemade Weapons / Shivs | 5 | `5, 5, 5, 5, 5` |
| `TOK_CLOTHES` | Clothes / Sneakers | 7 | `5, 3, 3, 2, 2, 1, 1` |
| `TOK_TEA` | Tea / Coffee | 7 | `5, 3, 3, 2, 2, 1, 1` |
| `TOK_CIGS` | Cigarettes | 9 | `4, 3, 2, 1, 1, 1, 1, 1, 1` |

### Bonus Tokens (18 tokens total, shuffled face-down per tier)
| id | bundle size | count | values (shuffled randomly) |
| :--- | :--- | :---: | :--- |
| `BON_3` | Exact 3-card sale | 7 | `3, 3, 2, 2, 2, 1, 1` |
| `BON_4` | Exact 4-card sale | 6 | `6, 6, 5, 5, 4, 4` |
| `BON_5` | 5 or more-card sale | 5 | `10, 10, 9, 8, 8` |

### Round & Control Tokens
- **Yard Control Token (`TOK_YARD_CONTROL`):** **1** token, worth **+5 points** at the end of the round.
- **Respect Seals (`SEAL_RESPECT`):** **3** tokens (first player to collect 2 wins the match).

### Board Layout (ASCII Map)
```text
Player B:  [Hand (hidden, max 7)]   [Bribed Guards (face-up)]   [Earned Tokens]
-----------------------------------------------------------------------------------
Center:    [Supply Deck]  |  Market: [Slot1] [Slot2] [Slot3] [Slot4] [Slot5]
                          |  Goods Token Stacks: [PHONE] [PILLS] [SHIV] [CLOTHES] [TEA] [CIGS]
                          |  Bonus Stacks (face-down): [BON_3] [BON_4] [BON_5]   [TOK_YARD_CONTROL]
-----------------------------------------------------------------------------------
Player A:  [Hand (hidden, max 7)]   [Bribed Guards (face-up)]   [Earned Tokens]
```

---

## 3. Setup
1. Place `3` **Bribed Guards (`UTIL_GUARD`)** cards face-up in the **Market** (slots 1–3).
2. Shuffle the remaining **52** cards to form the **Supply Deck**.
3. Deal **5** cards to each player as their starting hand.
4. Deal **2** more cards from the Supply Deck face-up into the **Market** (slots 4–5).
5. Both players immediately move any `UTIL_GUARD` cards from their starting hand face-up to their personal **Bribed Guards** zone (these do not count toward the 7-card hand limit).
6. Arrange the 6 **Goods Token** stacks in descending order (highest value on top).
7. Shuffle each of the 3 **Bonus Token** stacks separately and place them face-down.
8. Place `TOK_YARD_CONTROL` beside the stacks.
9. **First player:** Random for Round 1. In subsequent rounds, the loser of the previous round starts.

---

## 4. Turn or round flow
Players alternate turns. On your turn, you must perform **exactly 1** legal action from Section 5.
After resolving the action:
1. Refill the **Market** back to 5 cards from the **Supply Deck** (if cards remain).
2. Check the **Round End Conditions** (Section 8). If triggered, the round ends immediately; otherwise, pass the turn to the opponent.

---

## 5. Legal actions

1. **Take 1 Goods Card:**
   - *Precondition:* Your hand size is `< 7`, and the Market has at least 1 Goods card (non-`UTIL_GUARD`).
   - *Effect:* Move 1 Goods card from the Market into your hand. Refill the empty Market slot from the Supply Deck.
   - *Revealed info:* Both players know which card was taken.

2. **Exchange Cards (Multi-Swap):**
   - *Precondition:* You choose `N >= 2` Goods cards from the Market and swap them with **exact same number** `N` of cards from your hand and/or your **Bribed Guards** zone.
   - *Restrictions:*
     - You cannot take `UTIL_GUARD` cards from the Market with this action.
     - You cannot exchange a card for the exact same Goods type (e.g., cannot give `GOOD_TEA` and take `GOOD_TEA`).
     - After the swap, your hand size (excluding `UTIL_GUARD`) must not exceed `7`.
   - *Effect:* Swap the chosen cards simultaneously.
   - *Revealed info:* Both players see all cards entering and leaving the Market.

3. **Take All Bribed Guards:**
   - *Precondition:* At least 1 `UTIL_GUARD` card is in the Market.
   - *Effect:* Move **all** `UTIL_GUARD` cards from the Market face-up to your personal **Bribed Guards** zone. Refill all vacated Market slots from the Supply Deck.
   - *Revealed info:* Fully public.

4. **Sell Goods:**
   - *Precondition:* Choose `K` cards of a **single Goods type** from your hand:
     - If `GOOD_PHONE`, `GOOD_PILLS`, or `GOOD_SHIV`: `K >= 2`.
     - If `GOOD_CLOTHES`, `GOOD_TEA`, or `GOOD_CIGS`: `K >= 1`.
   - *Effect:*
     - Discard the `K` cards face-up to the discard pile.
     - Take the top `K` tokens from that Goods type's stack (if fewer than `K` tokens remain in the stack, take all remaining tokens).
     - If `K == 3`, draw the top token of `BON_3` (if non-empty).
     - If `K == 4`, draw the top token of `BON_4` (if non-empty).
     - If `K >= 5`, draw the top token of `BON_5` (if non-empty).
   - *Revealed info:* Both players see the sold cards and Goods Tokens taken; the Bonus Token value remains hidden until the end of the round.

---

## 6. Special elements and effects
- **`UTIL_GUARD` (Bribed Guards):**
  - Never occupy a slot in your 7-card hand limit; stored in a dedicated public zone.
  - Can be spent as currency in **Exchange Cards** actions.
  - Cannot be sold individually.
  - At the end of each round, the player with **strictly more** `UTIL_GUARD` cards than the opponent receives `TOK_YARD_CONTROL` (**+5 points**). If tied, neither player receives it.

---

## 7. Evaluation and resolution
At the end of a round:
1. Award `TOK_YARD_CONTROL` (+5 pts) to the player with strictly more `UTIL_GUARD` cards (if tied, no one gets it).
2. Reveal all Bonus Tokens earned by both players.
3. Sum points: `Total = Sum(Goods Tokens) + Sum(Bonus Tokens) + (TOK_YARD_CONTROL if held)`.
4. **Round Tie-Breakers (if Total points are tied):**
   - Player with **more Bonus Tokens** wins the round.
   - If still tied, player with **more Goods Tokens** wins the round.
5. The round winner receives **1 `SEAL_RESPECT`**.

---

## 8. End of game and scoring
- **Round End Conditions** (checked immediately after each turn):
  1. **3 Goods Token stacks are completely empty.**
  2. **Supply Deck is exhausted** and cannot refill the Market back to 5 cards.
  3. **No progress:** 20 consecutive turns (10 per player) pass with no card drawn from the **Supply Deck** and no sale. Exchanges and turns lost to the turn timer count toward the 20; taking a Goods card or the `UTIL_GUARD` cards (whose refill draws from the deck) or selling resets the count to 0. The round is scored normally (Section 7). The count is public, and the game warns both players when few turns remain.
- **Match End Condition:**
  - The first player to earn **2 `SEAL_RESPECT`** tokens wins the match immediately.

---

## 9. Game modes and variants
- **Standard Match:** Best of 3 rounds (first to 2 Respect Seals).
- **Quick Match (optional):** Single round, highest score wins using Section 7 tie-breakers.

---

## 10. Edge cases and FAQ
1. **Can I sell 4 `GOOD_CIGS` if only 2 `TOK_CIGS` remain in the stack?**
   - Yes. You discard all 4 cards, take the last 2 `TOK_CIGS` tokens, and still receive 1 `BON_4` Bonus Token (since you sold 4 cards).
2. **If I exchange 2 `UTIL_GUARD` cards for 2 Goods cards when I have 6 Goods cards in hand, is that legal?**
   - No. That would leave you with 8 Goods cards in hand, exceeding the hand limit of `7`.
3. **If the Supply Deck runs out *during* a refill after I take 1 card, does the round end immediately?**
   - Yes, because the Market cannot be refilled to 5 cards.
4. **Can I take only 1 `UTIL_GUARD` if there are 2 in the Market?**
   - No. Action 3 always takes **all** `UTIL_GUARD` cards currently in the Market.
5. **Can both players keep exchanging forever?**
   - No. After 20 turns in a row without a deck draw or a sale, the round ends and is scored as it stands (Section 8, condition 3).

---

## 11. Open questions
The implementation needed the readings below where the text allows more than one. Each one is the most literal reading; please confirm or correct.

1. **Exchange same-type ban (section 5.2):** no Goods type may appear on both sides of one exchange. Giving `GOOD_TEA` and `GOOD_CIGS` to take `GOOD_TEA` and `GOOD_PHONE` is rejected, not only a one-for-one TEA swap.
2. **Supply Deck exhaustion (section 8):** the round ends when a refill is needed and the deck cannot fill every empty slot. If the last deck card refills the Market to 5, play continues with an empty deck; exchanges and sales do not refill, so the round ends on the next take.
3. **Bonus Token values (sections 1 and 5.4):** hidden from both players, including the player who earned them, until the round ends. The round summary reveals every value.
4. **Selling from a short or empty stack (FAQ 1):** always allowed. The seller takes whatever tokens remain (possibly none) and still draws the bonus for the sale size if that bonus stack is not empty.
5. **Full tie after both tie-breakers (section 7):** no Respect Seal is awarded. In a Standard Match another round is played and the player who did not start the tied round starts the next one, so a match can last more than 3 rounds. A Quick Match ends in a draw.
6. **First player of round 1 (section 3.9):** decided by the room's first-move setting, whose default is random.
7. **Dealing order (section 3.3):** five cards to the first seat, then five to the second, then slots 4 and 5.
8. **Exchange placement (section 5.2):** given cards fill the vacated Market slots in slot order. Refills (sections 4 and 5) also fill empty slots in slot order.
9. **Yard Control (section 6):** counts the Guards in each Favors zone at round end; Guards spent in exchanges no longer count.
10. **Turn timer:** the platform timeout penalty applies. `lose_turn` passes the turn without an action; `lose_game` forfeits the match.
11. **Known cards:** a card taken from the Market is public, so the game shows which cards each player is known to hold until they sell or give them back.
---

## 12. Bots
Bots search with information-set MCTS. The `easy`, `medium`, `hard` and `aggressive` profiles differ in search budget and move temperature, which is what sets their strength, and in memory, tilt and style (docs/architecture.md, "Bot profiles").

**Memory.** A profile's `Forgetting` (0.5 in `easy`, 0 in the other built-in profiles; the benchmark's `memory` is 1 - Forgetting) is the chance, drawn afresh per sampled world, that the bot forgets each card of the discard pile (it may then also sit in the opponent's hand or the deck) and each card the opponent is publicly known to hold (that slot of the hand is sampled like the unknown ones). The deck keeps its real size.

**Personality weights.** Aggressiveness and RiskAversion only shape rollouts: the moves the search considers (including which exchanges survive pruning) and the evaluation ignore them. A rollout takes the best move under a cheap heuristic, or a random one 15% of the time, and plays every seat with the bot's own weights.

- **Aggressiveness** holds out for bonus tiers: a sale of 1 or 2 cards loses up to 1.5 points per missing card (at 1.0) while the stack still has at least 3 tokens, and every exchange gains up to 0.5.
- **RiskAversion** cashes in early and guards Yard Control: every sale gains up to 1 point and up to 1 more when the opponent is known to hold that good, taking Guards that win the Favors majority gains up to 3 more, and an exchange that gives up the majority loses up to 2 more.

**Final move choice.** A profile's Temperature and StyleMargin apply after the search (docs/architecture.md, "Room bots"); `easy` and `medium` use a temperature and only `aggressive` a style margin (values in docs/architecture.md, "Bot profiles"). For style the adapter rates each root move from the Market, the bot's own hand and the cards the opponent is known to hold: attack is 1 for a sale or a take of a good the opponent is known to hold (in an exchange, the share of taken cards that are) and for taking Guards that wins the Favors majority; risk is 0 for a sale and for taking Guards, 0.5 for taking one good and 1 for an exchange.

---

## 13. Localization
Code, identifiers and this document use the English names. The Spanish UI shows the original theme names: Central Yard is "Patio Central", the Market is "la Ventanilla", Bribed Guards are "Guardias Comprados", Yard Control is "Control del Patio", and the goods are Teléfonos / Chips, Analgésicos / Pastillas, Armas Caseras / Púas, Ropa / Zapatillas, Yerba / Café and Cigarrillos.

## 14. Card art
Prison market. Every card is a record in `frontend/src/games/centralyard/components/cardData.ts`: a worn kraft slip with tally marks for its copies in the deck, a pen drawing of the good, its name typed on (Special Elite, self-hosted under `frontend/public/fonts` with its Apache 2.0 licence) and a rubber stamp with the sale rule. The sale rule sets the stamp shape, the paper and the mount, so it never depends on colour: basic goods get a round stamp on ruled paper, expensive goods a double-box stamp on graph paper (both taped up, with a torn bottom edge), and the Bribed Guard favor a dashed oval stamp on a hatched hang tag. The back is a taped graph slip with the yard fence drawn inside a stamped ring.
