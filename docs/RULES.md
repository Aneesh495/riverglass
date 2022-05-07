# Table rules

The registry in [profile.go](../poker/profile.go) defines the supported profile IDs and their source URLs. The project revision is `riverglass-house-v1`. The live registry output is available through `make variants` once the command interface is built.

| Mechanism | Riverglass house rule |
| --- | --- |
| Blinds | Two blinds. In heads-up play the button posts the small blind and opens preflop. |
| Short Deck | The button posts the only blind. All seats ante. Flushes outrank full houses and A–6–7–8–9 is the lowest straight. |
| Integer wagers | A raise amount is the total wager on the current street. The pot-limit ceiling includes the call and its effect on the pot. |
| Fixed limit | The small bet is the big blind. The big bet is twice that amount. The cap is four wagers per street when more than two players remain. |
| Stud | Ante, exposed-card bring-in and completion. An open pair allows an optional big bet opening on fourth street in Stud high. |
| Draw | Discard counts are public. The original discard identities remain private. Use the stub first. On shortage, recycle eligible discards while forbidding a player from receiving any card they previously discarded. |
| Split and ties | Split each pot independently. The primary side receives the odd chip when splitting the pot. Within either side, distribute odd chips clockwise from the button. |
| Rotation | Change the game after six completed hands. Move the button once per hand and carry stacks across games. |

PokerStars supplies the [Short Deck](https://www.pokerstars.com/poker/games/six-plus/), [Courchevel](https://www.pokerstars.com/poker/games/omaha/courchevel/), [draw shortage](https://www.pokerstars.com/poker/games/draw/reshuffle/) and [8-Game](https://www.pokerstars.com/poker/games/8-game/) references. The [Poker TDA](https://www.pokertda.com/view-poker-tda-rules/) informs reopening. Pagat supplies [Five-card Stud](https://www.pagat.com/poker/variants/5stud.html), [Pineapple](https://www.pagat.com/poker/variants/texasholdem.html) and [H.O.R.S.E.](https://www.pagat.com/poker/variants/horse.html). BARGE supplies [Badeucy](https://www.barge.org/rulebook/badeucy.html), [Badacey](https://www.barge.org/rulebook/badacey.html) and [lowball comparison](https://www.barge.org/rulebook/lowball-scales.html).

Seat caps account for private cards, community cards and burns. Seven-card Stud at eight players can use a public river when the stub cannot cover one final card per active player. A–5 and Stud low ignore straights and flushes. 2–7 penalizes both and treats ace as high. Badeucy uses that ace-high convention for its Badugi half.
