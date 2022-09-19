# Build status

## Verified local work

- The native engine completed hands on all 27 individual profiles during transition tests. The exhaustive run compared 2,598,960 standard and 376,992 Short Deck five-card hands with a sort-based reference and checked 253,531 state transitions.
- The workbench in Chrome dealt No-limit Hold’em against a learned head, calculated the three-outcome weighted equity example, simulated 360 paired action continuations, showed a fold settlement and refund, replayed the saved hand, and reconnected after reload.
- HTTP contract tests exercised separate private credentials, stale writes, pause and resume, persistence across server reconstruction, a Courchevel editor branch and action EV.
- The walkthroughs complete 48 hands of 8-Game, 30 of H.O.R.S.E. and 30 of Dealer’s Choice. In 8-Game hand 13 under the current rules, the short stack won 35 chips from the 69-chip main pot. The 50-chip side pot split between the other two seats. An independent Omaha rank and chip audit reproduced both awards.
- The bounded small-game tests passed for Kuhn, a public split game, an exposed-card game and a private-draw game. Kuhn’s check used the analytic value and best-response enumeration across pure strategies.

## Requirement index

| ID | Status | Implementation and remaining evidence |
| --- | --- | --- |
| G01 | Passed | The [profile registry](../poker/profile.go) and [house rules](RULES.md) identify profile sources, revisions, limits, seat caps and exclusions. |
| G02 | Passed | [Independent high and lowball checks](../poker/rank_reference_test.go) covered 2,598,960 five-card deals per lowball ranker, both high decks and small exhaustive Badugi inputs. |
| G03 | Unverified | [Dealing](../poker/hand.go), [draws](../poker/action.go), [transition checks](../poker/hand_test.go). Extend rare shortage checks. |
| G04 | Unverified | [Wager tests](../poker/wager_rules_test.go) cover the preflop cap, short Stud bring-in and both fourth-street wager sizes. Expand three-way short raises and independent ledger coverage. |
| G05 | Passed | [Independent selection tests](../poker/rank_reference_test.go) covered 9 Omaha and Courchevel profiles, 1,000 deals each at three board widths. |
| G06 | Unverified | [Rank encodings](../poker/rank.go), [pot awards](../poker/ledger.go). More cross-variant showdown checks remain. |
| G07 | Unverified | [Chip accounting checks](../poker/hand_test.go). Stock, split eligibility, refunds and odd chips passed local probes. Complete the broader independent audit. |
| G08 | Unverified | [Conditional equity](../poker/equity.go) and [known fixtures](../poker/analysis_test.go). Extend the coverage study across streets and families. |
| G09 | Unverified | [Paired action EV and ICM](../poker/ev.go). Post-discard action EV conditions on own discards and public draw counts. Prior-recycle positions need a recycled-card belief model. |
| G10 | Unverified | [Small games](../smallgame/solve.go), [exact Kuhn comparisons](../smallgame/solve_test.go). Expand the independent checks for the other slices. |
| G11 | Unverified | Bounded actions and deadlines exist. Measure off-tree cost and fallback behavior. |
| G12 | Unverified | [Seat projections](../poker/view.go) and [HTTP tests](../internal/workbench/http_test.go). Extend hidden-state invariance across training, replay and served features. |
| G13 | Unverified | [Profile heads](../poker/campaign.go) trained under three seeds. Both learners resume deterministically from atomic profile checkpoints. Add final frozen model probes. |
| G14 | Failed | 162,000 matched hands with 6,000 per profile. Two profiles passed the profile margin. The paired-correction study also finished 162,000 learned hands and 162,000 controls. Only 2–7 Single Draw cleared its performance threshold. See [the paired results](RESULTS_V2.md). |
| G15 | Unverified | Public tendency features and toggled arena support exist. Held-out style, drift and degradation studies remain. |
| G16 | Unverified | Browser Hold’em and HTTP private-room flows passed. Complete browser coverage by profile. |
| G17 | Unverified | All three rotations complete in the CLI, including an independent Omaha Hi/Lo side-pot audit in 8-Game. Interactive mixed-table checks remain. |
| G18 | Unverified | Workbench, replay editor, known deck prefix and scenario forms exist. Live HTTP checks completed community, stud and draw hands. Expand browser coverage and arbitrary legal position input. |
| G19 | Unverified | Versioned mutations, bounded analysis and restart tests exist. Measure latency, constrained viewports and load. |
| G20 | Passed | The hosted verifier rejected nine alterations, including a forged rank, wrong Omaha hole count, forged side-pot award, wrong rotation and incorrect model mapping. See the [campaign results](RESULTS.md). |

## Evidence and publication

The [source-bound hosted campaign](RESULTS.md) ran from `d722190434f5a4dfbc8075ca1601a9836803cbc5` and completed all 162,000 arena hands. Both five-card draw profiles cleared the margin. Nine altered bundles were rejected. The original Mac arena is retained separately in `evidence/arena-v1/`.

Builds account for checkout and generated bytes and check available free space. The project cap is 5 GB. Hosted Linux checks exercise a clean environment alongside the existing Mac checkout.

Full acceptance and the release are incomplete.
