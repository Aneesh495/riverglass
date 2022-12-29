# Reproduce four execution paths

## Weighted river equity

Run `build/riverglass equity --in examples/weighted-holdem.json`. Each range entry is a two-card selection with a weight. Multiplying the entries' weights gives the joint mass before removing conflicts. The river is fixed and the ace pair overlaps another ace pair. The conflicting pair is removed, leaving three joint states and an exact first-seat share of 20/22. [Engine](../poker/equity.go) · [Known-truth test](../poker/analysis_test.go)

## Mixed 8-Game split

Run `make poker-demo` and open `build/demo-8-game.json`. Every record holds the button, prior stocks, profile ID, bot checkpoint head and projected settled view. Hands 1 to 6 use 2–7 Triple Draw. Hands 13 to 18 use fixed-limit Omaha Hi/Lo. Hand 13 uses a scripted sequence of legal raises with a short stack and an explicitly selected seed. The other 47 hands use variant-routed learned actions with the walkthrough's sizing bound. In the current example the main pot contains 69 chips, and the side pot contains 50 chips. The walkthrough searches a bounded range of starting stacks for one that can complete the orbit with the demonstrated all-in. The independent Python verifier enumerates two private and three board cards each time it checks the two separate winners. [Walkthrough](../cmd/riverglass/demo.go) · [Award audit](../scripts/audit_poker.py)

## Private room and reconnect

Run `make serve` and create a two-seat table with two human seats. The initial response supplies one invite per human. The guest credential receives the guest's projection and the host controls hand progression. Reloading the page retrieves the current room with the saved browser credential. The server can reconstruct a disk snapshot when restarted with the same room directory. [Room store](../internal/workbench/rooms.go) · [Recovery and privacy test](../internal/workbench/http_test.go)

## Failed replay and recovery

An illegally ordered action aborts the replay with its action index. To inspect a valid prefix in the editor, remove the failing action or choose a prefix before it. Comparison branches start from the same validated history. The verifier's negative-control runner alters an actor in a saved replay, updates the manifest and checks that the real replay command rejects it. [Replay](../poker/replay.go) · [Negative controls](../scripts/negative_controls.py)

## Locally generated evidence

Use a clean checkout. `make acceptance PROFILE=diagnostic RUN_ID=first-check` creates a new evidence directory. `make verify EVIDENCE=evidence/first-check` verifies it against that checkout and its built engine. A stamped full build additionally checks the hosted main revision. Full verification reports failure while release gates remain open. A diagnostic run verifies the evidence functions with a smaller arena. [Campaign writer](../scripts/campaign.py) · [Verifier](../scripts/verify_evidence.py)

## Action value and tournament prizes from a replay

Open an editor record at a decision before the hand completes, then choose **Analyze this position**. The workbench uses the acting seat's cards and public observations at that prefix. As with live analysis, it redraws latent cards from a stated belief rather than treating the known editor seed as available to the acting player.

To compare tournament outcomes, enter hypothetical prizes in descending order. The analyzer simulates each legal action and scores surviving stacks with the Independent Chip Model. Players knocked out in the same simulated hand rank by starting stack, with ties sharing the applicable prizes. The action report gives chip change and expected prize separately. When folding is legal, the prize estimate also shows its paired change against fold. [PokerStars ICM primer](https://www.pokerstars.com/poker/learn/lesson/icm-and-its-impact-on-tournaments/)

## Resuming training

Supply `--progress build/training-progress.json` to the `train` command. The trainer writes one atomic checkpoint after each completed profile. Run the same command with `--resume` to reuse its completed profiles. The engine digest, seed, policy revision and hands per profile must match. A partly trained profile restarts from its original deterministic seed.

## Exact final-draw equity

A single remaining draw can be enumerated under the existing published replacement policy when the stub has enough cards for every feasible starting assignment. A starting hand that stands pat receives the same prior mass as an equally weighted hand with many possible replacements. Each starting assignment normalizes its own runouts.

Exact Pineapple equity applies the discard at its defined stage. Before the Crazy Pineapple flop, exact calculations distinguish which three board cards inform the discard from the two later cards. Multiple remaining draws and final draws that need a recycle use the sampled path.


## Timed play tables

Select an optional turn clock before starting a Play table. The server starts
the timer after the previous action and any intervening bot actions. A timed
out seat checks where possible, folds when facing a wager, or discards the
minimum number of cards in index order. The draw default stands pat when
allowed. Pause saves the current budget and resume uses the remaining time.
An unpaused deadline survives a service restart, including elapsed downtime.
A timeout and a submitted action cannot both consume the same turn version.

Run `make smoke` to exercise an unattended timeout through the native HTTP
listener. The controlled-clock tests also verify pause, restart and the
deadline race without waiting for wall time.


## Action value after a draw recycle

The action comparison can continue from a prefix after the draw deck
recycles. It resimulates public wagers, folds and draw counts. History
sampling retains the observed recycle streets and conditions on the current
seat's ordered hand and unordered set of known discards. Anonymous card
labels are interchangeable under the selection model. Relabeling a matching
history pins the observed cards while preserving card ownership and every
seat's own-discard constraint for subsequent draws.

Historical discard indices are uniform conditional on their public count.
The model does not infer opponent hand strength from prior wagers or draws.
The sampler stops with an explicit error after 64 unsuccessful history
attempts per world, or at the overall request deadline. Both compared
continuations start from the same accepted world and random seed.

## Open an exact editor position

Choose Manual editor, then expand Open a specific position. Supply any
starting stacks, the first button seat and optional custom stakes. Stake
values are the small blind, big blind, ante and bring-in in that order.
The room uses the profile defaults for later hands and carries settled stacks
forward. The deal seed and known deck cards apply to the opening hand.

Enter one previous decision per line in turn order. For example, `call`
followed by `check` opens the first draw in heads-up 2–7 Triple Draw. Add
`discard 1 3` to reach the other seat's decision with that draw request
pending. Discard positions use one-based indices in the card display.
A single `discard` stands pat where legal. `raise 12` means raise to 12 chips
on that street.

The engine uses the same action legality checks as live play. Validation
reports the first rejected decision and seat. Valid prefixes can be played
forward, compared in Equity or reopened in Replay.

## Compare an off-menu action

Use Extra raise to for an exact legal wager or Extra draw choice for one-based
discard positions. Draw results identify each discarded card by its position.
Changing the position clears its old action values.

In the pinned river test, the menu bet of 2 earns 6 incremental chips
and a custom bet of 12 earns 16 with a royal flush and a check/call
continuation. The branches reuse sampled worlds. The 10-chip difference
measures an omitted action for that position and continuation only.

Exact equity reports work-budget exhaustion and directs multiple remaining
draws to sampled equity. Canceling analysis stops its rollouts without
committing an action. An expired HTTP analysis returns a timeout and
leaves the room available for retry. [Executable checks](../poker/approximation_test.go)

## Verify the browser workbench

The browser test uses Playwright and Chromium. It starts Riverglass with
isolated room snapshots and a 50-hand learned checkpoint per profile.
Set `RIVERGLASS_CHROMIUM` to an installed Chromium or Chrome executable
to reuse it.

```sh
npm install --prefix build/browser-tools --cache build/browser-tools/npm-cache --no-save --package-lock=false playwright@1.62.1
export NODE_PATH="$PWD/build/browser-tools/node_modules"
export PLAYWRIGHT_BROWSERS_PATH="$PWD/build/browser-tools/browsers"
build/browser-tools/node_modules/.bin/playwright install --only-shell chromium
make browser-smoke
```

The suite covers every profile in both modes, editor action comparisons,
private rooms, replay export, and the manual analyzer at desktop and phone
widths. It writes the source identity, executable digest, trace and two
screenshots to `build/browser-evidence/`. GitHub Actions saves these as the
`browser-verification` artifact. [Browser scenarios](../scripts/smoke_browser.cjs)
