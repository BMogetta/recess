# Game Rules Document: Bureaucracy

## 1. Overview
- **Player count:** 2 to 6 players (free for all, no teams).
- **Typical duration:** 15-25 minutes; one game is a series of short rounds.
- **Turn structure type:** Rounds. The player who took the last card starts the next round; inside a round the card travels from player to player until someone judges it.
- **Result:** one loser and no single winner. Every other player still at the table when the game ends wins.
- **Hidden information:**
  - Each player sees **their own hand** only, and everyone's **hand size**.
  - Every **Liability Tray** is face up and public.
  - Every **declaration** and who passed the card to whom is public, and so is who **looked** at the card in play.
  - The card in play is visible only to the player who chose it and to each player who looked at it before passing it on, until it is revealed.
  - Nobody sees the **10 cards removed** in a 2-player game, or the hand of a player who left.
- **Randomness:** the deck is shuffled once at setup from the per-game deal secret, so replaying the same moves reproduces the same game.

---

## 2. Components (exact counts)

### Deck (64 cards: 8 dossier types x 8 identical copies)
| id | name | glyph | hue | stamp | code |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `tax_audit` | Tax Audit | calculator | green | circle | TX |
| `zoning_citation` | Zoning Citation | crane | amber | hexagon | ZN |
| `noise_complaint` | Noise Complaint | megaphone | teal | diamond | NC |
| `health_violation` | Health Violation | rat | red | octagon | HV |
| `subpoena` | Subpoena | gavel | purple | square | SB |
| `permit_freeze` | Permit Freeze | snowflake | blue | shield | PF |
| `bribery_probe` | Bribery Probe | cash envelope | white | oval | BP |
| `asset_seizure` | Asset Seizure | padlock | grey | ticket | AS |

- Cards have no values and no effects. Copies of a type are identical.
- All card backs are identical.

### Other state
- **Liability Tray:** one per player, face up, holding the cards that player took. A card in a tray never returns to a hand.
- **Removed cards:** the 2-player removal and the hands of players who left, face down, out of play.

### Board layout
```text
Across the table: each other player's desk: hand size, Liability Tray
Middle (the desk): the card in play (face down, or face up for whoever saw it),
                   the declarations of the round, the last verdict
Own seat:          hand (secret), own Liability Tray, status and actions
```

---

## 3. Setup
1. With 2 players, remove 10 random cards from the shuffled deck without revealing them.
2. Deal all remaining cards one at a time starting from the first seat, so the deal is as even as possible; the first seats get the extra cards.
3. Hands are secret.
4. A random player starts the first round (the room's first-mover policy, whose default is random).

Hand sizes after the deal:

| Players | Removed | Hands |
| :---: | :---: | :--- |
| 2 | 10 | 27, 27 |
| 3 | 0 | 22, 21, 21 |
| 4 | 0 | 16 each |
| 5 | 0 | 13, 13, 13, 13, 12 |
| 6 | 0 | 11, 11, 11, 11, 10, 10 |

---

## 4. Round flow
1. **Offer:** the active player chooses a card from their hand, passes it face down to any opponent and declares a type. The declaration may be true or false.
2. **Respond:** the receiver chooses one of two options:
   - **Judge:** without looking at the card, say whether the declaration is true or false. The card is revealed (section 7).
   - **Pass it on:** look at the card secretly, then pass it face down to a player who has not been involved in this round, declaring the same type or a different one. The new receiver repeats step 2.
3. If every other player still in the game has been involved in the round, the receiver must judge.
4. The player who takes the card places it face up in their Liability Tray.
5. The player who took the card starts the next round, unless the game ended (section 8).

"Involved" means the starter and every player who received the card this round.

---

## 5. Legal actions
| Phase | Who | Action | Payload |
| :--- | :--- | :--- | :--- |
| Offer | the round's starter | Pass a card from the hand to an opponent with a declaration | `{"action":"offer","card_id":17,"to":"<player>","declared":"tax_audit"}` |
| Respond | the receiver | Judge the declaration true or false | `{"action":"judge","verdict":"true"}` or `"false"` |
| Respond | the receiver, when someone is not involved yet | Look at the card | `{"action":"look"}` |
| Pass on | the receiver who looked | Pass the card to a player not involved, with a declaration | `{"action":"pass_on","to":"<player>","declared":"subpoena"}` |

- A receiver who looked must pass the card on; they can no longer judge it.
- The declaration is free: any of the eight types, whatever the card is.
- `card_id` identifies one physical card (ids 0 to 63, eight per type in table order). It is hidden from everyone but the player who passed it while the game runs.

---

## 6. Special elements and effects
- **Liability Tray:** public; it is the only score in the game.
- **One away:** a tray holding 3 copies of a type is one card from a sanction; the UI marks those stacks with a heavy outline and a warning notch.

---

## 7. Evaluation and resolution
When the receiver judges, the card is revealed and compared with the **last** declaration made in the round:

| Verdict | Declaration was | Verdict is | Takes the card |
| :--- | :--- | :--- | :--- |
| true | true | right | the player who passed it to the receiver |
| true | false | wrong | the receiver |
| false | false | right | the player who passed it to the receiver |
| false | true | wrong | the receiver |

---

## 8. End of game and scoring
The game ends immediately when a player meets either condition. That player is the loser:
- **Sanction:** they have 4 cards of the same type in their Liability Tray.
- **Empty hand:** they must start a round but have no cards in hand.

The sanction is checked first, on the player who just took the card. Everyone else still in the game wins. On a table of two, the other player is recorded as the winner; with more players the platform records one loss and a win for every other player still seated (`engine.Result.LoserID`), and ranks the loser below them.

---

## 9. Game modes and variants/settings
One mode. The room's platform settings apply (first-mover policy, turn timer). With more than two players, the rematch policy `loser_first` starts the next game with the loser and `winner_first` with the seat after the loser (see "Rematch votes" in `docs/architecture.md`).

---

## 10. Edge cases and FAQ
1. **Can I pass the card back to the player who gave it to me?** No: they are involved in the round already.
2. **Can I declare the same type I received?** Yes, or any other type.
3. **I passed my last card. Do I lose?** Only if you end up having to start a round with no cards: when you take that card (or any later one) and must start the next round.
4. **Turn timer:** the timer plays a default action for the phase, whatever the room's timeout penalty: on an offer, a card drawn at random from the hand to the next seat, declaring a type drawn at random too, both from the deal secret and the number of rounds played, so the same state always times out the same way (a fixed card, such as the lowest id, would follow type order and hint at the card's type, and always declaring the truth would tell everyone the right verdict); on a response, a verdict of true; on a pass-on, the next uninvolved seat with the same declaration. There is no turn to skip, and a forfeit would end the game for every player.
5. **Leaving the table (surrender):** the player is out for good. Their hand leaves the game unseen and their tray stays face up on the table. If they had passed the card in play, or were holding it, it goes into the hand of the other player of that hand-off, who starts the next round with it. If they were the last player the card could go to and the receiver had already looked, the card goes into the receiver's hand and the receiver starts the next round. A round cut short this way still counts as played, so the next round gets a new number. If they were due to start a round, the next seat starts it. When one player is left, that player wins.

---

## 11. Implementation notes and open questions

### Rules decisions
1. **One loser on the platform:** the platform used to record only a winner or a draw. `engine.Result.LoserID` lets a game end with one loser: every other player still seated gets the `win` outcome and rank 1, the loser `loss` and rank 2, and players who left keep `forfeit` below them. On a table of two the result also names the winner, so the match summary headline reads as for any 2-player game; with more players the headline is neutral and the reason line names the loser. The stored result keeps the loser (`game_results.loser_id`), so a finished game reloaded later, or its replay, shows the same status and result as the live end.
2. **Deal order:** "as evenly as possible" is a round-robin deal from the first seat, so the first seats get the extra cards.
3. **The starter sees the card:** the player who chose it knows it, so the starter is the first entry of `seen_by`.
4. **Hues:** the theme has eight suit hues, so the types use green, amber, teal, red, purple, blue, white and grey. Each type also has its own glyph, stamp outline and code, so the hue is never the only cue.

### Hidden information and views
5. **What each player sees:** their own hand, every hand size, every tray, the declarations, who looked, the removed count, and the card in play only once they chose it or looked at it. The deal secret and the removed cards are never sent.
6. **Spectators** see no hand and no card in play.
7. **Move payloads:** the `card_id` of an offer is removed from the move shown to every viewer except the mover. After the game, replays show every move in full.

### Bots
8. **Policy, not search:** bots play a heuristic policy through `bot.Decider` on their own filtered view (the same one a player gets), so they never read another hand or a card they did not see.
   - **Offer:** the card type and opponent with the most copies of that type already in the opponent's tray (pressure toward a sanction), with a slight preference for shedding types the bot holds many of and a little noise.
   - **Declaration:** the truth, or with the bluff rate a different type, weighted by how many copies of each type the bot cannot place.
   - **Verdict:** the chance the declaration is true from the copies the bot cannot place (its hand, every tray and a card it saw are placed) under a 50% honesty prior; a declared type with no copy left unplaced is surely false. When the estimate is within 30 points of even, the bot passes the card on (when it can) if a wrong verdict would put a third or fourth copy in its own tray, or by its pass rate; otherwise it calls true with the estimated probability.
   - **Pass-on:** to the uninvolved player with the most copies of the card's type in their tray.
9. **Personality:** Aggressiveness raises the bluff rate (25% at 0, 65% at 1) and RiskAversion the pass rate on uncertain cards (20% at 0, 70% at 1). Search parameters, Temperature, StyleMargin, the memory axis and tilt do nothing in this game. The benchmark declares `aggressiveness` and `risk_aversion`.
10. **Strength:** the policy loses about 3 in 10 two-player games against uniform random play (a test keeps it under 4 in 10).

### Open questions
None at present.

---

## 12. Localization
Code, identifiers and this document use the English names. The Spanish UI calls the game "Burocracia", a dossier an "expediente" and the Liability Tray the "bandeja de responsabilidades". The types are "Auditoría fiscal", "Infracción urbanística", "Denuncia por ruidos", "Infracción sanitaria", "Citación judicial", "Permiso congelado", "Investigación por soborno" and "Embargo de bienes". The Spanish UI uses the voseo ("Pasá un expediente", "Juzgalo o pasalo").

## 13. Card art
Municipal office. Every type is a record (glyph, stamp outline, ring pattern, tab position, code, hue) in `frontend/src/games/bureaucracy/components/cardData.ts`, drawn by one face: a manila case folder (`FolderSheet`) with the case code on its tab, the type's name, a rubber stamp (`CaseStamp`: the outline, a solid, dashed or dotted inner ring and the glyph from `DossierGlyph`) and a footer with the copies in the deck. The back is a closed folder with the municipal seal, a town hall under a ring of dots, in the theme accent. Liability Tray stacks (`TrayToken`) are offset folder edges with the type's glyph and count; three of a kind gets a heavy outline and a warning notch, four a double outline crossed out. The table material is a city ledger: ruled rows, a margin rule and a faint received stamp ring.
