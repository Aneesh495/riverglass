# Depth-bounded reconstruction

Replaying history requires original random order, exact setup and legal state transitions.

Reconstruct from setup, initial seed and ordered decisions under the same rule revision. Reject an action at the first unreachable step.

Snapshots of every full hand state would be larger and harder to compare for semantics. Seeded replay is compact and only reproducible with a compatible engine and rules revision.

[Implementation and context](../../poker/replay.go)
