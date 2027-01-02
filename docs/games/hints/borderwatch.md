# Borderwatch: hint inventory

Everything Borderwatch can show a player, classified with the criterion in [README.md](README.md). Rules of the game: [../borderwatch.md](../borderwatch.md).

"Today" is the behavior when this inventory was written. Rows where today and the decision differ are changes still to make in the game.

| # | What the game shows | Today | Layer | Decision | Why |
|---|---|---|---|---|---|
| 1 | Hand cards that cannot be played are disabled with the reason (side full, Order limit, second Champion) | Always | A | Always | The platform enforces the rule; hiding the reason only turns it into trial and error |
| 2 | A play by click only offers legal destinations | Always | A, E | Always | The player has picked a card; an illegal destination would be refused anyway |
| 3 | Cards on the board, discard piles, secured posts, deck sizes, Orders played by each player | Always | B | Always | Public at a physical table |
| 4 | Turn line: which phase it is and what kind of action it expects ("draw a card", "return two cards") | Always | Flow | Always | Interface flow, as long as it states no C, D or F fact (see row 9) |
| 5 | Formation and sum of a complete side ("Royal Phalanx 18") | Always | C | **Hint** | Recognising a formation and adding its values is the player's own reading of the table |
| 6 | Potential formation of an incomplete side ("potential Royal Phalanx") | Always | C | **Hint** | A projection of what the side could become |
| 7 | "Claimable by you" / "Claimable by X" on each post, including the provable in advance claim | Always | C | **Hint** | Both the full against full comparison and the proof against every unplayed troop card are work the player does at the table; the server still computes them to accept a claim (layer A) |
| 8 | Marking every hand card that can be played now, before one is picked | Hints only | D | Hint | Points out options before intent; disabled cards (row 1) still show what cannot be played |
| 9 | Outline and badge on the claims available now, and "claim a post or play a card" in the turn line | Outline with hints; line always | D | **Hint** | Both point to claims a proof says are possible. With hints off, the turn line says the claim phase is open without saying that any post is claimable |
| 10 | Legal destinations after a card is picked | Outline and badge with hints only | E | Always (plain style); outline and badge with hints | Response to intent: the player already chose the card |
| 11 | Legal destinations highlighted while dragging a card, the one under it highlighted more | Not built (#1049) | E | Always (plain style); outline and badge with hints | Same as row 10 |
| 12 | What a play achieves: it completes a formation, makes a post claimable, wins the game | Not built | F | Hint | A one-move consequence |
| 13 | Tracker of the troop cards not yet played | Not built | C | Hint | Remembering what has been played is part of the game |
| 14 | Which play is best, what the opponent holds, odds of a draw | Not built | G | Never | Strategy |

## Claims with hints off

Rows 7 and 9 make claim availability a hint, without changing the claim rules:

- During the claim phase, with hints off, the claim action is offered on every contested post where the player's side is full (a precondition anyone can see), whether or not the claim would hold.
- A claim that does not hold is refused with a plain message and changes nothing: the claim phase stays open and the player can still claim another post or play a card.
- With hints on, the claim action is offered only on posts the player can claim now, marked as a hint, and the posts show who can claim them.

## Settings that change how a play is made

- **Play without confirmation** (`game_settings.borderwatch.play_without_confirmation`, to be added with #1049): with it on, a hand card is dragged onto its destination and played on drop; with it off, the play is click the card, click the destination. Drag and drop is tied to this setting, as in Root Access. It changes how a play is entered, not what the player is shown, so it is independent from hints.
