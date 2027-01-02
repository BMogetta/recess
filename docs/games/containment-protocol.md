# Game Rules Document: Containment Protocol

## 1. Overview
- **Player count:** 2 to 5 players (fully cooperative: one team against the game).
- **Typical duration:** 20-30 minutes.
- **Turn structure type:** Alternating turns.
- **Hidden information (core twist):**
  - Each player **cannot see their own hand** (cards face away from their owner).
  - Each player **can see every other player's hand**, every **installed Cable Module**, every **discarded card** (face-up), the remaining **Scan Tokens** and the **Voltage Faults**.
  - Nobody can see the face-down **Module Deck**.
- **Randomness:** the 50-card Module Deck is shuffled at setup (60 cards with the Advanced Mode multicolor modules).

---

## 2. Components (exact counts)

### Base deck (50 cards total)
- **5 cable colors (systems):** `RED`, `BLUE`, `GREEN`, `YELLOW`, `WHITE`.
- **Value distribution per color (10 cards each, identical for all 5 colors):**
  - Value `1`: **3** copies
  - Value `2`: **2** copies
  - Value `3`: **2** copies
  - Value `4`: **2** copies
  - Value `5`: **1** copy

### Tokens
- **Scan tokens (clue tokens):** **8** in total. All start in the supply.
- **Voltage faults (strike tokens):** **3** in total. None is triggered at the start; the game ends in defeat when the 3rd fault is triggered.

### Special components (Advanced Mode only, 10 cards)
| id | name | quantity | attributes | effect summary (full effect in section 6) |
| :--- | :--- | :---: | :--- | :--- |
| `MULTI` | Multicolor cable (optical core) | 10 | Color: `MULTI` (same 3/2/2/2/1 distribution) | Adds a 6th system stack to complete (max score becomes 30). |

### Board layout
```text
Central table (public):
  Systems (build 1 -> 5 ascending):
    [RED: 0]  [BLUE: 0]  [GREEN: 0]  [YELLOW: 0]  [WHITE: 0]
  Supplies:
    [Module Deck (face-down)]   [Discard pile (public, grouped by color/value)]
    [Scan tokens: 8/8]          [Voltage faults: 0/3]

Players (hands visible to everyone EXCEPT the owner):
  P1: [C1] [C2] [C3] [C4] ([C5] if 2-3 players)
  P2: [C1] [C2] [C3] [C4] ([C5] if 2-3 players)
  ...
```

---

## 3. Setup
1. Shuffle the 50 Module cards (60 with the multicolor modules) and place them face-down as the **Module Deck**.
2. Set the 5 (or 6) **System Stacks** to height `0`.
3. Place **8 scan tokens** in the supply; **0 faults** are triggered.
4. **Starting hand size by player count:**
   - **2 or 3 players:** deal **5** cards to each player.
   - **4 or 5 players:** deal **4** cards to each player.
   - Cards face outward: the owner cannot see their own cards, every teammate can.
5. **First player:** random.

---

## 4. Turn flow
Players take turns clockwise. On your turn you must perform **exactly 1** of the 3 legal actions (section 5). After resolving it:
- Check for **immediate defeat** (3rd fault triggered) or **immediate victory** (all 5, or 6, stacks at `5`).
- If the **Module Deck** became empty during this turn's draw, the **final round** starts: every player, including the one who drew the last card, gets **1 more turn** (so `N` turns remain), then the game ends.

---

## 5. Legal actions

1. **Give a scan (clue):**
   - *Precondition:* at least **1 scan token** in the supply.
   - *Effect:*
     - Spend **1 scan token**.
     - Choose **1 teammate** and name **either** a single **color** (for example `BLUE`) **or** a single **value** (for example `1`).
     - Point out **all** cards in that teammate's hand that match. You **must** point out at least 1 card: a clue that matches nothing is illegal.
   - *Revealed info:* the teammate keeps that information on those exact cards for the rest of the game. The cards that were not pointed out are known **not** to have that color or value.

2. **Discard a module:**
   - *Precondition:* **fewer than 8** scan tokens in the supply.
   - *Effect:*
     - Put 1 card from your hand face-up on the **discard pile** (it is revealed to you as well).
     - Recover **+1 scan token** (capped at `8`).
     - Draw **1 card** from the Module Deck (if it is not empty).

3. **Play (install) a module:**
   - *Precondition:* none (always legal while you hold a card).
   - *Effect:*
     - Reveal 1 card from your hand.
     - **If legal** (its value is exactly `height + 1` of its color's stack): place it on that stack.
       - **Bonus:** a legally played **`5`** recovers **+1 scan token** (only if the supply holds fewer than 8).
     - **If illegal** (duplicate, out of order, or the stack is already complete): put it face-up on the discard pile and trigger **+1 fault**.
     - In both cases, draw **1 card** from the Module Deck (if it is not empty).

---

## 6. Special elements and effects
- **Communication restriction:** outside a scan, players may not reveal, hint or encode the color or value of any card in any hand.
- **Fault limit:** the 3rd fault ends the game **immediately** in defeat (score `0`).
- **Completing a stack:** playing a `5` legally onto a `4` immediately grants `+1` scan token (only if the supply holds fewer than 8). Discarding a `5` grants nothing extra.
- **Multicolor modules (Advanced Mode):**
  - Add a 6th system stack (`MULTI`) with the same 10-card distribution (`3x1, 2x2, 2x3, 2x4, 1x5`).
  - *Strict rule:* "multicolor" cannot be named as a clue. When a standard color (`RED`, `BLUE`, ...) is named, `MULTI` cards **also** match it.

---

## 7. Evaluation and resolution
- The final score is the sum of the stack heights (`0` to `25` in Base Mode, `0` to `30` in Advanced Mode).
- If the 3rd fault is triggered, the system detonates and the team scores **`0`**.

### Score rating table (Base Mode, 0 to 25)
| Score | Rating |
| :---: | :--- |
| `0-5` | Horrible (the spectators boo) |
| `6-10` | Mediocre (scant applause) |
| `11-15` | Honorable (it won't go down in history) |
| `16-20` | Excellent (the crowd is delighted) |
| `21-24` | Extraordinary (it will be etched in memory) |
| `25` | Legendary (absolute perfection; the audience will never forget this night) |

### Score rating table (Advanced Mode, 0 to 30)
| Score | Rating |
| :---: | :--- |
| `0-5` | Horrible (the spectators boo) |
| `6-10` | Mediocre (scant applause) |
| `11-15` | Honorable (it won't go down in history) |
| `16-20` | Excellent (the crowd is delighted) |
| `21-24` | Extraordinary (it will be etched in memory) |
| `25-29` | Legendary (the audience is left speechless) |
| `30` | Divine (the stars, jealous of the show, abandon the sky) |

---

## 8. End of game and scoring
- **Immediate defeat:** faults reach `3`.
- **Immediate victory:** all 5 stacks reach `5` (all 6 in Advanced Mode).
- **Deck exhausted:** when the last card is drawn, each player (including the one who drew it) takes **1 final turn**. Then the stack heights are added up.

---

## 9. Game modes
- **Base Mode:** 50 cards (5 colors), max score **25**.
- **Advanced Mode:** add the 10 multicolor cards (60 total), 6 stacks, max score **30**.

---

## 10. Edge cases and FAQ
1. **Can I give a clue that points out 0 cards ("you have no RED cards")?** No. A scan must point out **at least 1** card.
2. **Can I discard while the supply holds 8 scan tokens?** No. Give a scan or play a module.
3. **What if I legally play a `5` with 8 scan tokens in the supply?** The `5` is installed; no extra token (capped at `8`).
4. **If I play illegally on the last turn and trigger the 3rd fault, do we keep our score?** No. The 3rd fault is always an immediate defeat with score `0`.

---

## 11. Open questions
The rules leave no gap in card counts, clues, faults or end triggers. The implementation still had to pick a reading in the places below; each is the most literal one. Please confirm or correct.

1. **Final round length (sections 4 and 8):** the turn that draws the last card does not count. After it, exactly `N` more turns are played (one per player, in turn order), so the player who drew the last card plays once more, last.
2. **Outcome of a finished game:** all stacks at `5` is a team **victory**; the 3rd fault is a **defeat** with score `0`; ending after the final round is **completed** with the stack total as the score (even a total of 25 cannot happen that way, since all stacks at 5 ends the game first).
3. **Rating table in Advanced Mode (section 7):** with six systems (maximum 30) the game uses its own table, above: `25-29` is "Legendary" with a different verdict and only `30` is "Divine". The Base Mode table is used whenever the maximum is 25.
4. **Hand order and clue memory (section 5.1):** cards stay in the order they were drawn, oldest first; a new card goes to the newest end. Clue information belongs to the card, not to the slot, so it moves with the card when an older card leaves the hand.
5. **Card identity on the wire:** every card carries a number assigned by its position in the shuffled deck, so a player can point at a card in their own hand without knowing what it is. The number says nothing about the card.
6. **Multicolor clue memory (section 6):** a card pointed out by a color clue is known to be "that color or multicolor"; a card not pointed out is known to be neither. Two different color clues on the same card prove it multicolor.
7. **Turn timer:** with the platform's `lose_turn` penalty, a player who times out takes an automatic safe action: discard their oldest card that no clue has touched (their oldest card if every card was touched) while the supply holds fewer than 8 tokens; with 8 tokens, the next player is told the value of their oldest card. With `lose_game`, the session ends as a team defeat with score `0`.
8. **Leaving the game:** one player surrendering abandons the session for the whole team: it is recorded as a defeat with score `0`.
9. **Spectators** (and anyone else who is not seated) see no card in any hand while the game runs, only the clue marks, the stacks, the discard pile and the tokens. Showing them every hand would let a player read their own cards from a second account. Once the game is over, every hand is revealed to everyone.
10. **Communication restriction (section 6):** it is a table rule the game cannot enforce; the UI reminds players of it. Chat stays available.

---

## 12. Bot conventions
Bots follow fixed conventions, so a human can predict them and play along:

- **Focus of a clue:** the target's oldest card that no clue has touched yet (the chop) when the clue touches it, otherwise the newest card the clue touches for the first time.
- **Play clue:** a focus that is not the chop was playable when the clue was given. The same holds for a chop focus, unless the clue named the value `5` or no card the focus could be was playable at the time: then it is a **save**, which only protects the card.
- **Bots play** a card when every identity its clues and the visible cards allow is playable, or when it is the focus of a play clue whose candidates are all still playable (with 2 faults only certain plays).
- **Bots save** the next player's chop when it is the last copy of a needed card (every `5` included) and that player has nothing to play.
- **Bots discard** known trash first, otherwise their chop.
- **Final round:** with at most 1 fault, a bot with nothing better gambles on its card most likely to be playable.

Every profile plays these conventions with the same rule-based policy: there is no search, so iterations, determinizations, Temperature, StyleMargin, Aggressiveness, RiskAversion, the memory axis (`Forgetting`) and tilt (`TiltSensitivity`) do nothing in this game. A weaker or more daring teammate is not a feature in a cooperative game, and a different convention set would break mixed bot tables.

Bot-only tables average about 19 points in Base Mode (200 fixed seeds, 2 to 5 players) and about 22 of 30 in Advanced Mode.

---

## 13. Localization
Code, identifiers and this document use the English names. The Spanish UI shows the original theme names: Containment Protocol is "Protocolo de Contención", scan tokens are "Fichas de Escaneo", voltage faults are "Fallos de Voltaje", the Module Deck is the "Mazo de Módulos", the System Stacks are the "Sistemas", and the rating labels are "Horrible (los espectadores abuchean)", "Mediocre (escasos aplausos)", "Honorable (no pasará a la historia)", "Excelente (el público queda encantado)", "Extraordinario (quedará grabado en la memoria)" and "Legendario (perfección absoluta; el público no olvidará jamás esta noche)"; in Advanced Mode "Legendario (el público se queda sin palabras)" and "Divino (las estrellas, celosas del espectáculo, abandonan el cielo)". The cable colors are Rojo, Azul, Verde, Amarillo, Blanco and Multicolor (Núcleo Óptico).

## 14. Card art
Lab schematic. Every card is a record (system, value) in `frontend/src/games/containmentprotocol/components/cardData.ts`, drawn on a blueprint grid: a warning band, a label row (`SYS-R`, "Red cable"), a hazard placard with the system letter and the value, a build diagram of the system's five modules filled up to the value, and a footer with the module code and its copies (3/2/2/2/1 of 10). Each system has its own placard shape and band pattern besides its hue: Red a diamond with hazard stripes, Blue a circle with ruler ticks, Green a hexagon with chevrons, Yellow a triangle with dots, White a square with a checkerboard, Multicolor an octagon with a spectrum band. A card the viewer cannot see is a dashed sealed placard showing the value clue or "?", lettered chips for the systems clues named, the values 1 to 5 still possible (ruled-out values are not drawn, and the row is left out once the value is known), and redaction bars. When the clues pin down the system, the card is drawn in that system's tint, band and placard shape with its letter and cable name, and the chips are left out; when they pin down both system and value, the whole face is shown. Under each hand card the same knowledge appears as the possible system pips and digits, each row left out once its answer is known. The deck back is a blueprint with hazard bands and an empty sealed placard.
