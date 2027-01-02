# Move hints: what counts as a hint

A game can show a player much more than the cards on the table: which moves are legal, what a formation is worth, what a play would achieve. Some of it is the game itself and is always shown. Some of it is help, a **hint**, shown only when the player turns on the move hints setting (`show_move_hints`) and never in ranked sessions, where the game screen wraps the table in `HintsAllowed allowed={false}`.

This document is the criterion that decides which is which. Each game keeps an inventory next to this file (one file per game, for example [borderwatch.md](borderwatch.md)) that lists everything the game can show, the layer it belongs to and the decision with its reason.

## The layers

Everything a game can show falls in one of seven layers, ordered from the game itself to playing the game for the player.

| Layer | What it is | Question it answers | Rule |
|---|---|---|---|
| **A. Rules** | What the player may not do, and why | "Is this allowed?" | Always shown |
| **B. Public state** | What lies on the table in plain view | "What is there?" | Always shown |
| **C. Bookkeeping** | Sums, rankings, proofs and memory a player at a physical table would work out from what they can see | "What is it worth? What is left?" | Hint |
| **D. Options before intent** | Points out what the player can do before they show what they want to do | "What can I do?" | Hint |
| **E. Response to intent** | The player has picked or grabbed something; the game shows where it can go | "Where does this go?" | Always shown |
| **F. One-move consequence** | What a given play achieves, one move ahead | "What does this get me?" | Hint |
| **G. Strategy** | Which play is better | "What should I do?" | Never shown, not even with hints on |

### A. Rules

The platform enforces the rules, so the player is always told when something is not allowed and why: a blocked card stays disabled with its reason, a refused move says what rule it broke. Hiding this would not make the game harder, only turn every rule into trial and error.

### B. Public state

Anything every player at a physical table can see: cards played face up, discard piles, secured markers, deck sizes, counters the rules make public. It is shown as it is, without interpretation.

### C. Bookkeeping

A player at a physical table reads the table and does the work: adds values, recognises a formation, remembers which cards have been played, proves that a claim holds. That work is part of playing well, so the game doing it for the player is a hint, even when every input is public. This holds for the current value of a complete group as much as for what an incomplete one could become.

The platform still computes these facts where the rules need them (to accept a claim, to end a round). Computing them to enforce a rule is layer A; showing them to the player is layer C.

### D. Options before intent

Marking which hand cards can be played, which targets exist or which claims are available, before the player has picked anything, tells them what to look at. It is a hint. Rules (layer A) may still leave the same information visible by elimination, for example a disabled card among enabled ones; that is fine, the hint is the pointer, not the fact.

### E. Response to intent

Once the player has picked a card or started dragging it, the game shows where it can legally go. This adds nothing the rules do not already force the player to know, since an illegal destination would be refused anyway. It is always shown, including in ranked, with a plain style.

With hints on, the same destinations also get the hint marking (the dashed `hintTargetClass` outline and a `HintMarker` badge), and layer F facts may be added to them.

### F. One-move consequence

What a given play achieves right away: it completes a formation, wins a cell, makes a claim possible, ends the game. It is a hint, in line with the platform rule that hints point out legal moves and one-move facts.

### G. Strategy

Which move is better, what the opponent probably holds, the odds of a draw. Never shown, with or without hints: that is the bots' job, not the table's.

## Turn guidance is not a hint

A line that says which phase the player is in and what kind of action it expects ("draw a card", "return two cards") is interface flow, not help, and is always shown. It stops being flow and becomes a hint when it reveals a layer C, D or F fact, for example "you can claim a post" when only a proof says so.

## How hints are shown

- A hint never uses colour alone: hinted items get the dashed `hintTargetClass` outline plus a `HintMarker` glyph, and their accessible name says it in words.
- Hand and zone cards take `hint: true` on their `CardEntry`; the card kit draws the mark on the card's pose.
- Games read the setting only through `useHintsEnabled()` (`frontend/src/ui/hints/`), which is false in ranked sessions.

## Adding a game

Every game ships an inventory file here, named after the game id, with one table: each thing the game can show, what it does today, its layer, the decision and the reason. Review it against this criterion when the game's table or help changes.
