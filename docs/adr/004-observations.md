# Observation projection

A live seat and a reconstructing editor have different information boundaries.

Build a new seat-specific observation for live inference and transport. Preserve latent seeds and discard indexes in privileged replay records.

One shared DTO for gameplay and editors would expose fields unintentionally. Explicit projection requires each new visible field to be reviewed for actor, spectator and historical visibility.

[Implementation and context](../../poker/view.go)
