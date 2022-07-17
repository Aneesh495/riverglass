# Architecture

The Go core owns the deal, the betting state and settlement. The TypeScript client renders a seat projection and submits an action identity with a version. The room handler resolves the seat credential and commits the accepted action before bot play advances.

| Mechanism | Implementation | Diagram |
| --- | --- | --- |
| Runtime composition | [Server entry](../cmd/riverglass/serve.go), [HTTP workbench](../internal/workbench/http.go) | [Runtime SVG](diagrams/runtime.svg) |
| Rule dispatch | [Profile registry](../poker/profile.go) | [Registry SVG](diagrams/registry.svg) |
| Transition order | [Hand](../poker/hand.go), [Action](../poker/action.go) | [Lifecycle SVG](diagrams/lifecycle.svg) |
| High and low selection | [Rank selection](../poker/rank.go) | [Selection SVG](diagrams/selection.svg) |
| Chip and refund accounting | [Ledger](../poker/ledger.go) | [Ledger SVG](diagrams/ledger.svg) |
| Private room access | [Room store](../internal/workbench/rooms.go), [Seat projection](../poker/view.go) | [Privacy SVG](diagrams/privacy.svg) |
| Range conditioning | [Exact and sampled analysis](../poker/equity.go) | [Equity SVG](diagrams/equity.svg) |
| Action comparison | [Branch simulation](../poker/ev.go) | [Action value SVG](diagrams/action-value.svg) |
| Learning and serving | [Training loop](../poker/campaign.go), [Policy routing](../poker/policy.go) | [Policy SVG](diagrams/policy.svg) |
| Mixed game | [Walkthrough](../cmd/riverglass/demo.go) | [Rotation SVG](diagrams/rotation.svg) |
| Room recovery | [Replay](../poker/replay.go), [Atomic JSON write](../internal/artifact/json.go) | [Recovery SVG](diagrams/recovery.svg) |
| Scientific verification | [Campaign writer](../scripts/campaign.py), [Independent verifier](../scripts/verify_evidence.py) | [Evidence SVG](diagrams/evidence.svg) |

Each editable Graphviz source is next to its SVG. The opened SVGs document current behavior. Run `make docs` to validate diagrams and local Markdown links. The [design decisions](adr/README.md) record alternatives and tradeoffs.

## Numeric contracts

Chips, stacks, pots and street raise-to amounts use integer chips. Floating-point values represent probabilities and expectations. The equity report returns a fractional share in [0, 1]. The action-value report returns chips from the current stack, with equal-seed samples paired to fold when available. These are conditional estimates under the policy printed with the result. The arena expresses gains in big blinds for no-limit and pot-limit games and big bets for fixed-limit games.

A replay specifies a rules profile, initial button, stacks, stakes, a deck seed and an ordered list of accepted actions. The seed and discard indexes are privileged. Ordinary HTTP state uses the visible seat projection. The editor can inspect and export the reconstruction record it owns.

## Ownership and failure

Table progression and room writes run under the room store lock. A fork isolates an analysis snapshot from live mutations. Analysis callers share a fixed slot pool and a request deadline. A room mutation checks the version before it acts. It publishes the new state after a successful snapshot write. Files are encoded into a temporary sibling, synced and renamed. A saved state that cannot be parsed or replayed causes recovery to fail with its reported error.

The live app listens on loopback by default. A remote private room deployment needs an address reachable from invited participants and HTTPS termination outside the local server. It has no payments or cash-out path.
