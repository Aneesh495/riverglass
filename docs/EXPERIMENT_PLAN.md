# Experiment plan

## Diagnostic protocol v1

Correctness checks compare five-card ranks with a separately implemented sort-based reference and check independently computed category frequencies. The state sweep checks deck membership, uniqueness and chip stock after every recorded decision. Weighted-equity diagnostics compare exact joint enumeration to a known conditional probability and a finite-sample interval. Branch EV is measured against the remaining stack at the original decision.

A small training run checks that all heads are initialized and updated, the checkpoint contains each registry ID, and inference supplies legal actions. It is suitable for local play and checks, with no skill threshold.

## Arena protocol v1

Training seeds 1301, 1307 and 1319 each use 10,000 hands per profile. The learner alternates seats, plays against balanced, conservative and pressure-coded rules, and sees short-stacked and three-way hands in the training sequence. Profile heads and their value baselines are fitted independently. Policy choices include legal minimum and one medium raise, and a restricted menu of legal discard sets. Evaluation allows opponents the same time budget per hand, with learning disabled for the baseline.

The primary matchup uses rule parameters fixed before the run, balanced baselines, 60-chip starts and an independent deal stream per profile and seed. For each profile there are 1,000 mirrored pairs per training seed. Both learner seats share the deal seed and button, and the pair is the grouped evaluation unit. Report mean and 95% interval using the three independently trained seeds as the highest-level groups. Report units as big blinds for no-limit and pot-limit, and big bets for fixed limit.

The practical target is at least +0.05 units per hand, with a lower interval bound above zero. Report every profile, including negative means. Family comparisons and severe regression bounds still need a frozen aggregation contract before full acceptance.

Adapted and unadapted runs use the same deals and the same checkpoint. Adaptation uses decayed public counts with smoothing between hands. Sparse evidence, style drift and pressure testing are secondary measures.

## Compute and storage

Use local CPU only. Go's cache and all generated files remain within the project. Write each arena row as JSON Lines for streaming inspection. Cap prospective project storage at 5 GB, keep build outputs in one cache, and require sufficient available disk space for the planned growth. No acquisition, cloud account or paid hardware is required. Run the bounded diagnostic before the arena and retain test errors or interrupted output explicitly.
