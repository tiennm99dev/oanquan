# Rules

Ô ăn quan is a folk game with no rulebook, and its rules vary by region and
household. This page is the rule set this game plays. The engine in
[`server/internal/rules/`](../server/internal/rules/) is its executable form,
with worked positions in its tests. The Vietnamese page at `/rules`
([`web/src/routes/rules/+page.svelte`](../web/src/routes/rules/+page.svelte))
says the same thing to players.

## This game's conventions

Sources agree on sowing, relaying and capturing. These rules are choices made
for this game, not folk rules, and another table may play them differently.

- **Quan non.** A quan square holding fewer than 5 small stones cannot be
  captured. It is a common house rule, and some players omit it.
- **The empty-quan gap.** A quan square with no quan stone and no small stones
  counts as an empty square before a capture. Sources conflict here: Vietnamese
  Wikipedia treats any empty square this way, and English Wikipedia ends the
  turn.
- **Stones nobody counts.** Small stones in quan squares at the final count, and
  quan stones still on the board at a stall or supply end, belong to nobody. The
  higher final count wins and equal counts draw, so a win can be below 36 and a
  draw below 35-35. No source settles who gets these stones.

Each one is explained in its section below.

## Board

Twelve squares form a ring. Squares 0 and 6 are quan squares and belong to
neither player. Squares 1 to 5 are player A's row, and squares 7 to 11 are
player B's row.

```text
      11  10   9   8   7      B's row
  0                       6   quan squares
       1   2   3   4   5      A's row
```

Direction `+1` is counterclockwise as drawn here, and `-1` is clockwise. A
client may turn the board by 6 squares to show its player's row at the bottom,
which keeps the sense of direction.

The game starts with 5 small stones on every row square and 1 quan stone on each
quan square. A small stone is worth 1 point and a quan stone 10, for 70 points in
all.

## A turn

The player picks a non-empty square in their own row and a direction. Quan
squares can never be picked. The direction stays fixed for the whole turn.

**Sowing.** Lift every small stone from the square and drop one on each following
square, quan squares included. Twelve or more stones also drop on the square they
came from. Quan stones never move during sowing.

**After the last stone.** Only the next square matters, so a last stone landing
inside a quan square does not itself end the turn. A square is *empty* when it
holds no small stones and no quan stone.

1. The next square is a quan square that is not empty: the turn ends.
2. The next square is a row square with stones, on either side: lift them and sow
   on. This is a relay.
3. The next square is empty, whether a row square or a quan square: run the
   capture check on it.

**Capture check.** Look at the square after the empty one.

1. If it is empty too, the turn ends with no capture.
2. If it is a quan square protected by quan non, the turn ends with no capture.
3. Otherwise capture everything on it. If the square after that is empty, repeat
   the check from there. If it holds anything, the turn ends, because a capture
   never relays.

A player can capture from their own row. A quan square can only be captured this
way, never relayed.

From the start position, A playing square 1 in direction `+1` sows up to square 6,
relays from square 7 and ends on square 0. Square 1 is now empty, so A captures
the 6 stones on square 2. Square 3 holds stones, so the turn ends. The small stones
are `[1,0,0,6,6,6,1,0,6,6,6,6]`.

### Quan non

A quan square holding fewer than 5 small stones cannot be captured, and the quan
stone does not count toward the 5, so both quan squares start protected.
Protection also applies to a square whose quan stone has gone. Capturing a square
with 5 or more takes its small stones and its quan stone, if it still has one.

Example: square 3 holds 1 stone, square 6 holds 4 and its quan stone. A plays 3
`+1`: the stone lands on 4, square 5 is empty, and square 6 is protected, so A
gains nothing.

A captured quan stone never returns. Its square still receives sown stones, and
it can be captured again once it holds 5 or more.

### The empty-quan gap

A quan square with no quan stone and no small stones counts as an empty square
when it is the next square, both after sowing and after a capture. A quan square
holding a quan stone or any small stone still ends the turn.

Example: the quan stone on square 6 has gone, square 4 holds 1 stone and square 7
holds 3. A plays 4 `+1`: the stone lands on 5, square 6 is a gap, and A captures
the 3 on square 7. With 1 stone on square 6, or with its quan stone still there,
the same move captures nothing.

One chain moves two squares at a time, and both quan squares have even numbers.
So in one chain a quan square is either a gap or a capture target, never both.

## Spreading and borrowing

If all 5 squares of a player's row are empty at the start of their turn, they
place 1 stone on each. This is automatic and does not use up the turn, and they
then move.

The stones come from the player's own captured stones first. Any shortfall comes
from the opponent's captured stones and is added to the player's debt. A quan
stone already captured counts as 10 points of stock, so it can be spent this way.

Debt is repaid only at the final count, never by later captures.

## How a game ends

After the capture chain finishes, and then at the start of the next turn, the
checks run in this order:

1. **Both quan stones captured.** This is the normal end.
2. **Supply.** The mover's row is empty and the two players hold fewer than 5
   captured stones between them, so the row cannot be filled. A partial spread is
   not allowed. Otherwise any spread happens here.
3. **Repetition.** The position after the spread occurs for the third time. A
   position is the small stones, the quan stones, the captured stones and the
   player to move. The starting position counts as the first occurrence.
4. **No progress.** 60 consecutive turns have passed with no capture and no spread,
   read on the counter after any spread has reset it. So a player reaching 60 with
   an empty row spreads, and play continues.
5. **Turn limit.** 500 total turns have been played.

All of these go to the final count.

Debt is not part of a repeated position because it only grows. A real 14-move
cycle borrows on every pass, and with debt in the position it would never repeat,
so the game would never end.

The game ends when both quan *stones* are captured rather than when both quan
squares are empty, because quan non would make the second stall: a square under 5
stones cannot be captured, and a careful player will not feed one up to 5.

## Final count

1. Stones on each row go to the player who owns that row.
2. **Stones nobody counts.** Small stones in quan squares, and quan stones still on
   the board after a stall or supply end, belong to nobody. They appear on the
   result screen as "không tính".
3. Each player holds their captured stones plus their row.
4. Debts are repaid. Mutual debts net off first, and the rest is capped at what the
   debtor holds.
5. The higher final count wins, and equal counts draw.

The two counts plus the uncounted stones always total 70, which is why a win can be
below 36 and a draw below 35-35. With 30 and 28 captured and 12 stones left in quan
squares, 30 wins. With 30 each and one quan stone left on the board, the game is a
draw.

The cap keeps both counts within 0 to 70. A player who holds 3 and owes 5 pays 3
and ends on 0: with 37 captured and 10 on their row, the opponent ends on 50, and
the two quan stones left on the board are the other 20.

## Leaving

A player who leaves a running online game loses, whatever the score. A closed tab
that does not return inside the reconnect window counts as leaving. The stones are
still counted for the breakdown, but the winner is the player who stayed, and the
result shows the reason "bỏ cuộc" with no verdict from the count.

A bot or same-device room has no one else to award the game to, so its room closes
instead when its player is gone.

## Who moves first

The first game in a room has a random first mover, and later games in that online
room alternate. "Chơi lại" against the bot or on the same device opens a new room,
so those games are always random.

## The clock

Online games have a 30-second turn clock. When it expires, the server plays a
uniformly random legal move. Animation time is not counted, so the clock starts
once the animation of every turn sent so far has finished. Bot and same-device games
have no clock.
