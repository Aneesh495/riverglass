# Build status

## Verified local work

- The native engine completed hands on all 27 individual profiles during transition tests. The exhaustive run compared 2,598,960 standard and 376,992 Short Deck five-card hands with a sort-based reference and checked 253,000 state transitions in the updated house revision.
- The workbench in Chrome dealt No-limit Hold’em against a learned head, calculated the three-outcome weighted equity example, simulated 360 paired action continuations, showed a fold settlement and refund, replayed the saved hand, and reconnected after reload.
- Chrome opened a replay at its first decision, compared a custom raise with
  folding, and rendered the expected payout at a 390-pixel viewport. A timed
  table kept its paused budget on reload and settled on expiry. The custom
  editor settled a 15-chip main pot and a 30-chip side pot by keyboard, and
  opened a Triple Draw decision with two opponent discards pending.
- HTTP contract tests exercised all 27 profiles in Play and Manual editor,
  replay settlements in both modes, editor action analysis for every profile,
  and 108 completed mixed-table hands.
- HTTP contract tests exercised separate private credentials, stale writes, pause and resume, persistence across server reconstruction, a Courchevel editor branch and action EV.
- The walkthroughs complete 48 hands of 8-Game, 30 of H.O.R.S.E. and 30 of Dealer’s Choice. In 8-Game hand 13 under the current rules, the short stack won 35 chips from the 69-chip main pot. The 50-chip side pot split between the other two seats. An independent Omaha rank and chip audit reproduced both awards.
- The bounded small-game tests passed for Kuhn, a public split game, an exposed-card game and a private-draw game. Kuhn’s check used its analytic value. All four best responses matched an independent terminal-sequence calculation across 12 test policies in both seats.

## Requirement index

| ID | Status | Implementation and remaining evidence |
| --- | --- | --- |
| G01 | Passed | The [profile registry](../poker/profile.go) and [house rules](RULES.md) identify profile sources, revisions, limits, seat caps and exclusions. |
| G02 | Passed | [Independent high and lowball checks](../poker/rank_reference_test.go) covered 2,598,960 five-card deals per lowball ranker, both high decks and small exhaustive Badugi inputs. |
| G03 | Passed | The [profile transition sweep](../poker/hand_test.go) checks stock and legality. Targeted fixtures cover the Stud common river, a constrained draw recycle and disjoint eligible replacements. |
| G04 | Passed | [Fixed-limit fixtures](../poker/wager_rules_test.go) cover caps, half-wager completion and reopening, Stud bring-ins and fourth-street options. [Pot-limit size and no-limit reopening fixtures](../poker/hand_test.go) check multiway action. |
| G05 | Passed | [Independent selection tests](../poker/rank_reference_test.go) covered 9 Omaha and Courchevel profiles, 1,000 deals each at three board widths. |
| G06 | Passed | [Twelve pinned live showdowns](../poker/showdown_reference_test.go) check ranking and awards. Identical deals distinguish standard high from Short Deck and 2–7 from A–5. Other fixtures cover a board tie, qualifying and absent lows, Razz, Badugi, and both split draws. |
| G07 | Passed | An [independent chip-by-chip ledger](../poker/ledger_reference_test.go) matched settlement in 61,300 configurations, including eligibility, splits, scoops, ties, refunds and odd chips. |
| G08 | Passed | [Grouped uncertainty checks](../poker/equity_coverage_test.go) compared 384 sampled intervals against eight nondegenerate exact stages. Every interval contained its exact share. Independent Hold’em and final-draw fixtures check weighted normalization. |
| G09 | Passed | [Paired action EV and ICM](../poker/ev.go), [analytic payout probes](../poker/icm_test.go), off-menu raises and [recycled draw histories](../poker/recycle_belief.go) use documented continuation and belief assumptions. |
| G10 | Passed | [Small-game strategy exports](../smallgame/solve.go), the [terminal-sequence oracle](../smallgame/sequence_oracle_test.go) and exact Kuhn checks cover the four bounded slices. |
| G11 | Passed | [Paired branches](../poker/approximation_test.go) quantify a ten-chip gap from omitting a river bet under a fixed call policy. Custom bets and discards use engine legality. Tests cover cancellation, unsupported exact draws, work budgets and [HTTP deadline recovery](../internal/workbench/http_test.go). |
| G12 | Passed | The [latent card permutation test](../poker/observation_test.go) covered all 27 profiles, public and private views, replay, both learner feature vectors and inference, and paired EV. Recycled draws have a [separate invariance check](../poker/recycle_belief_test.go). |
| G13 | Passed | [Frozen policy probes](../poker/policy_probe.go) exercise phase-specific inference, legal choices and learned changes on every profile. Both learners resume deterministically from atomic profile checkpoints. |
| G14 | Failed | 162,000 matched hands with 6,000 per profile. Two profiles passed the profile margin. The paired-correction study also finished 162,000 learned hands and 162,000 controls. Only 2–7 Single Draw cleared its performance threshold. See [the paired results](RESULTS_V2.md). |
| G15 | Failed | [The 213,840-hand holdout](ADAPTATION_RESULTS.md) established no consistent gain from public history. The measured 16-hand adaptation is disabled in the workbench. |
| G16 | Passed | [Browser smoke](../scripts/smoke_browser.cjs) completes 54 hands and replays across all 27 profiles in Play and Manual editor, analyzes 27 editor prefixes, and completes a private table with two humans and a learned bot. |
| G17 | Passed | All three rotations completed through CLI and HTTP, with stack and button carryover, variant routing and the audited Omaha split-pot. Optional play clocks survive pause and restart. |
| G18 | Passed | [Browser scenarios](../scripts/smoke_browser.cjs) cover weighted Hold’em, exposed Razz, Omaha Hi/Lo, sampled draws, side pots by keyboard, a custom discard at 390 px, and cancel-and-retry. |
| G19 | Passed | The [bounded traffic study](EXPERIMENT_PLAN.md#workbench-concurrency-and-recovery-workload) checked 280 requests, conflict handling and restart with twelve tables. Compatibility and latency are scoped to that workload. |
| G20 | Passed | The [hosted verifier](https://github.com/Aneesh495/riverglass-poker/actions/runs/46163659635) rejected ten altered bundles, including forged latency as well as incorrect ranks, hole counts, awards, rotation and model routing. |

## Evidence and publication

The [source-bound hosted campaign](RESULTS.md) ran from `d722190434f5a4dfbc8075ca1601a9836803cbc5` and completed all 162,000 arena hands. Both five-card draw profiles cleared the margin. Nine altered bundles were rejected. The original Mac arena is retained separately in `evidence/arena-v1/`.

The [repeat hosted campaign](https://github.com/Aneesh495/riverglass-poker/actions/runs/46163659635)
used source `ed885b03b6d2ddd22ef465bb1979bf487e277bca`. It completed another
162,000 hands with the same two profiles clearing the margin. All ten negative
controls were rejected. The source-matched verifier independently reproduced
those outcomes from the retained Linux bundle. The twelve-room workload
recorded p95 values of 11.11 ms for reads, 6.36 ms for writes, 76.65 ms for
360-sample action analyses and 2.97 ms for reconnects on that runner.

The subsequent house-v3 run `full-house-v3-20261128` used source
`7739b77be6a85581db776a28ba82e00a17926b27`. Its 162,000 hands independently
verified again. Fixed-limit five-card draw returned +0.097 big bets per
hand with a 95% interval of [+0.013, +0.182]. No-limit five-card draw returned
+0.141 big blinds per hand with an interval of [+0.003, +0.279]. The other
25 profiles missed the strength criterion. The verifier rejected eleven
control bundles. The source-checkout test and packaged preview passed in
the [hosted checks for that revision](https://github.com/Aneesh495/riverglass-poker/actions/runs/46164678094).

The [Check workflow](../.github/workflows/check.yml) runs the browser suite
against the packaged workbench source and saves its trace and screenshots as a
GitHub Actions artifact. The private-room scenario also checks guest
reconnection and the downloaded replay projection.

Builds account for checkout and generated bytes and check available free space. The project cap is 5 GB. Hosted Linux checks exercise a clean environment alongside the existing Mac checkout.

Full acceptance and the release are incomplete.
