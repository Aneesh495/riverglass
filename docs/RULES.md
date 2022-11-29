# Table rules

The registry in [profile.go](../poker/profile.go) defines the supported profile IDs and their source URLs. The live registry is available through `make variants`. Fixed-limit profiles now use `riverglass-house-v3`. Older fixed-limit records retain v2 where specified. Records without a rules revision reconstruct under v1.

| Mechanism | Riverglass house rule |
| --- | --- |
| Blinds | Two blinds. In heads-up play the button posts the small blind and opens preflop. |
| Short Deck | The button posts the only blind. All seats ante. Flushes outrank full houses and A–6–7–8–9 is the lowest straight. |
| Integer wagers | A raise amount is the total wager on the current street. The pot-limit ceiling includes the call and its effect on the pot. |
| Fixed limit | The small bet is the big blind. The big bet is twice that amount. The cap is four wagers per street when more than two players remain. The preflop big blind counts as the opening wager. An eligible player facing a short all-in below half a wager may complete to the anchored full amount. A half-wager increase, including one reached by multiple short all-ins, counts toward the cap and reopens under the per-seat threshold. |
| Stud | Ante, exposed-card bring-in and completion. The bring-in moves clockwise if the designated player is all-in for the ante. An open pair in Stud high allows an opening big wager or a big raise over a small wager on fourth street. A full big wager sets the increment for the rest of the street. |
| Draw | Discard counts are public. The original discard identities remain private. Use the stub first. On shortage, recycle eligible discards while forbidding a player from receiving any card they previously discarded. |
| Split and ties | Split each pot independently. The primary side receives the odd chip when splitting the pot. Within either side, distribute odd chips clockwise from the button. |
| Rotation | Change the game after six completed hands. Move the button once per hand and carry stacks across games. |

PokerStars supplies the [Short Deck](https://www.pokerstars.com/poker/games/six-plus/), [Courchevel](https://www.pokerstars.com/poker/games/omaha/courchevel/), [draw shortage](https://www.pokerstars.com/poker/games/draw/reshuffle/) and [8-Game](https://www.pokerstars.com/poker/games/8-game/) references. The [Poker TDA](https://www.pokertda.com/view-poker-tda-rules/) informs reopening. Pagat supplies [Five-card Stud](https://www.pagat.com/poker/variants/5stud.html), [Pineapple](https://www.pagat.com/poker/variants/texasholdem.html) and [H.O.R.S.E.](https://www.pagat.com/poker/variants/horse.html). BARGE supplies [fixed-limit completion rules](https://www.barge.org/rulebook/limit.html), [Badeucy](https://www.barge.org/rulebook/badeucy.html), [Badacey](https://www.barge.org/rulebook/badacey.html) and [lowball comparison](https://www.barge.org/rulebook/lowball-scales.html).

Seat caps account for private cards, community cards and burns. Seven-card Stud at eight players can use a public river when the stub cannot cover one final card per active player. A–5 and Stud low ignore straights and flushes. 2–7 penalizes both and treats ace as high. Badeucy uses that ace-high convention for its Badugi half.

## Profile source notes

| Profiles | References and house choices |
| --- | --- |
| Standard Hold’em and Short Deck | [Pagat](https://www.pagat.com/poker/variants/texasholdem.html), [PokerStars 6+](https://www.pokerstars.com/poker/games/six-plus/). The 36-card rules use a button blind and antes. |
| Omaha and Courchevel | [Omaha 8](https://www.pokerstars.com/poker/games/omaha/high-low/), [Five-card Omaha 8](https://www.pokerstars.com/poker/games/omaha/5-card-high-low/), [Six-card Omaha 8](https://phenompoker.com/blog/omaha-poker-rules/), [Courchevel 8](https://www.pokerstars.com/poker/games/omaha/courchevel/high-low/). Solve high and low using separate two-card selections when beneficial. |
| Seven-card Stud, Stud 8, Razz | [Stud](https://www.pokerstars.com/poker/games/stud/), [Stud 8](https://www.pokerstars.com/poker/games/stud/high-low/), [Razz](https://www.pokerstars.com/poker/games/razz/). The profiles differ at showdown and Razz reverses the exposed-card opener. |
| Five-card Stud | [Pagat](https://www.pagat.com/poker/variants/5stud.html). One down card and four up cards. |
| Five-card Draw and 2–7 | [High Draw](https://www.pokerstars.com/poker/games/draw/), [2–7 Single](https://www.pokerstars.com/poker/games/draw/2-7/single/), [2–7 Triple](https://www.pokerstars.com/poker/games/draw/2-7/). The house recycle rule excludes a player's own earlier discards from their replacements. |
| A–5, Badugi, Badeucy and Badacey | [Lowball scales](https://www.barge.org/rulebook/lowball-scales.html), [Badugi](https://www.barge.org/rulebook/badugi.html), [Badeucy](https://www.barge.org/rulebook/badeucy.html), [Badacey](https://www.barge.org/rulebook/badacey.html). Badeucy uses ace-high Badugi. Badacey uses ace-low Badugi. |
| Pineapple and Crazy Pineapple | [Pagat](https://www.pagat.com/poker/variants/texasholdem.html). Pineapple discards before betting. Crazy Pineapple discards after the flop betting round. |
| Rotations | [H.O.R.S.E.](https://www.pagat.com/poker/variants/horse.html), [8-Game](https://www.pokerstars.com/poker/games/8-game/), [BARGE catalogue](https://www.barge.org/rulebook/). Dealer’s Choice is a fixed Riverglass preset. |

Catalogue exclusions include joker games, overs betting, legacy draw opening restrictions, alternate short-deck rankings, and Pineapple Hi/Lo. The registry lists an explicit seat cap and wagering structure for each supported profile.
