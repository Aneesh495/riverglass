# Exact profile dispatch

Games share state mechanics and differ in deck, forced bets, reveal order, eligible card subsets and rank semantics.

Resolve an immutable profile ID before dealing. Rotations specify ordered profile IDs and exact hand counts for legs.

A base Hold’em profile with options would allow silent fallback for split-pot draw and stud differences. A registry makes unsupported combinations explicit and requires evidence per ID.

[Implementation and context](../../poker/profile.go)
