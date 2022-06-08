# Build status

## Verified local work

- The native engine completed hands on all 27 individual profiles during transition tests. The exhaustive run compared 2,598,960 standard and 376,992 Short Deck five-card hands with a sort-based reference and checked 253,531 state transitions.
- The workbench in Chrome dealt No-limit Hold’em against a learned head, calculated the three-outcome weighted equity example, simulated 360 paired action continuations, showed a fold settlement and refund, replayed the saved hand, and reconnected after reload.
- HTTP contract tests exercised separate private credentials, stale writes, pause and resume, persistence across server reconstruction, a Courchevel editor branch and action EV.
- A 48-hand 8-Game walkthrough switched every six hands. It recorded five 2–7 discard decisions and 156 exposed stud cards. That run did not produce an Omaha Hi/Lo side pot. Separate accounting tests exercised split side pots.
- The bounded small-game tests passed for Kuhn, a public split game, an exposed-card game and a private-draw game. Kuhn’s check used the analytic value and best-response enumeration across pure strategies.

## Requirement index

| ID | Status | Implementation and remaining evidence |
| --- | --- | --- |
| G01 | Unverified | [Profile registry](../poker/profile.go), [house rules](RULES.md). Finish the source audit and record exclusions. |
| G02 | Unverified | [Differential and lowball checks](../poker/rank_test.go). Both high rank exhaustions passed. Expand independent low and selection cases. |
| G03 | Unverified | [Dealing](../poker/hand.go), [draws](../poker/action.go), [transition checks](../poker/hand_test.go). Extend rare shortage checks. |
| G04 | Unverified | [Legal amounts and reopening](../poker/hand.go). Pot arithmetic and cumulative reopening have checks. Complete the independent fixed-limit and bring-in suite. |
| G05 | Unverified | [Selection](../poker/rank.go) and [early reveals](../poker/hand.go) have direct checks. Sample more independent four-, five- and six-card constructions. |
| G06 | Unverified | [Rank encodings](../poker/rank.go), [pot awards](../poker/ledger.go). More cross-variant showdown checks remain. |
| G07 | Unverified | [Chip accounting checks](../poker/hand_test.go). Stock, split eligibility, refunds and odd chips passed local probes. Complete the broader independent audit. |
| G08 | Unverified | [Conditional equity](../poker/equity.go) and [known fixtures](../poker/analysis_test.go). Extend the coverage study across streets and families. |
| G09 | Unverified | [Paired action EV and ICM](../poker/ev.go). Post-discard action EV needs a historical belief model. |
| G10 | Unverified | [Small games](../smallgame/solve.go), [exact Kuhn comparisons](../smallgame/solve_test.go). Expand the independent checks for the other slices. |
| G11 | Unverified | Bounded actions and deadlines exist. Measure off-tree cost and fallback behavior. |
| G12 | Unverified | [Seat projections](../poker/view.go) and [HTTP tests](../internal/workbench/http_test.go). Extend hidden-state invariance across training, replay and served features. |
| G13 | Unverified | [Profile heads](../poker/campaign.go) trained under three seeds. Add frozen per-profile model probes and resumable training state. |
| G14 | Failed | 162,000 matched hands with 6,000 per profile. Two profiles passed the profile margin. Many profiles fell short. |
| G15 | Unverified | Public tendency features and toggled arena support exist. Held-out style, drift and degradation studies remain. |
| G16 | Unverified | Browser Hold’em and HTTP private-room flows passed. Complete browser coverage by profile. |
| G17 | Unverified | The 48-hand 8-Game walkthrough passed the rotation sequence. Additional full rotations and the integrated side pot remain. |
| G18 | Unverified | Workbench, replay editor and scenario forms exist. Complete arbitrary legal position input and browser coverage for stud and draw. |
| G19 | Unverified | Versioned mutations, bounded analysis and restart tests exist. Measure latency, constrained viewports and load. |
| G20 | Unverified | Replay rejects an altered actor and checkpoint validation rejects a missing head. The source-bound evidence verifier and semantic negative-control suite remain. |

## Evidence and publication

The primary arena source was `1e5d2b4b9fd20b8c46ee3ba30b323fa5acc13ce9`. The three local checkpoints each trained for 10,000 hands per profile. The per-profile raw rows and summary are in `evidence/arena-v1/`. The work used the local checkout. A direct fast-forward push to the public repository succeeded. The core engine, workbench and small-game solver were verified on the hosted main branch at `5ea674e6b22407866a660ab8efe47420606fc620`.

The storage preflight recorded 409,155,465,216 bytes allocated in the Mac's APFS container against the 400,000,000,000-byte project constraint for the device. The checkout and generated files occupied 189,227,008 bytes at the same sample. New Mac builds stopped after that measurement. The hosted Linux runner provides a separate environment for builds and tests.

Full acceptance and the release are incomplete.
