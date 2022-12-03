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

## Arena protocol v2

This protocol evaluates a learned correction to the existing balanced policy. It uses the same legal action menu as v1. For each labeled decision, the trainer samples two deals from the learner's observation and evaluates a randomly selected alternative and the baseline action on each deal. Both branches use the same simulation seed and named continuation style. The target is the difference in terminal stacks, in the profile's wagering unit. Training then fits per-action corrections with a bounded online regression step. The deployed policy uses the baseline action unless a learned alternative predicts an incremental improvement larger than 0.10 units. Branches after a prior recycle are outside the training label model. The serving policy still has a legal action for those positions.

Training seeds are 2303, 2311 and 2333, each with 6,000 hands per profile across two- and three-seat settings and mixed opponent styles. The primary comparison uses 1,000 mirrored pairs per profile per seed against the frozen balanced opponent, with deal seed 90,000 plus the training seed. The independently trained groups supply the confidence interval. The practical margin remains +0.05 units with the lower interval bound above zero. Retain the v1 outcomes. The v2 control uses the same fallback with the learned correction disabled, using the same deals and seat order. Results must identify each variant and neither a warm-up workload nor the control qualifies as a trained profile comparison.

## Public-history adaptation study

The adaptation study uses the three frozen v2 checkpoints from the paired-correction study. It compares a 16-hand window of public counts against the same policy with no history input. Opponent behaviors are call-heavy, polarized and a switch from call-heavy to polarized at mirrored pair 110. Neither held-out style was part of v2 training. Each condition and seed uses 220 mirrored pairs per profile and the same deals for both models, beginning at deal seed 131,000 plus the checkpoint seed.

Report paired gain from adaptation in wagering units per hand across the three training seeds. Report the first 16 pairs and the 16 immediately following the style switch separately to show cold-start and response behavior. Positive mean and a lower 95% bound above zero in all three conditions support general improvement for a profile. Preserve evidence of degradation and inconclusive outcomes.


## Workbench concurrency and recovery workload

The integration measurement starts an isolated loopback server with temporary
snapshots and exercises 12 independent two-seat editor rooms. Two simultaneous
writes target the same version of each room. One must commit and the other
must return a version conflict. Next, 12 workers make 20 reads each while four
360-sample action analyses start concurrently. The server then restarts and
all 12 clients must recover the exact same versions and views.

Latency is elapsed client time including serialization, loopback HTTP and
persistence on the named host. The nearest-rank 95th-percentile budgets are
500 ms for reads, writes and reconnects, and 7,500 ms for analyses. Four
analysis requests exercise the configured concurrency bound. Their sample
size describes this workload and is insufficient to infer a general
production p95. The raw trace and independently recalculated summary are
included in each new diagnostic and full bundle.


## Frozen inference probes

The fixed deal and table conditions in [policy-probes.json](../examples/policy-probes.json)
exercise betting, Stud streets and draw decisions from reachable hands. Before
each passive advance, the probe runs the actual frozen checkpoint and a copy
whose fitted weights have been zeroed. Both use the same observation and coin.
The trained action must be legal, and every profile must have at least one
decision that changes under removal of the fitted weights. Each arena seed
saves its probe results. The verifier loads those same checkpoint bytes and
replays all of the probe cases without retraining. This is an inference and
routing check. Return and uncertainty are measured separately in the arena.


## Sampled equity interval coverage

Use eight fixed reachability fixtures covering weighted Hold’em, a Short Deck
flop, an Omaha Hi/Lo turn, Courchevel's first visible card, Razz with one
exposed card per seat, a final 2–7 draw, a final split draw, and a Crazy
Pineapple flop. Each fixture has a nondegenerate exact seat-one share and
a frozen count of legal exact outcomes. Some fixtures pin dead cards to
keep exact enumeration tractable. The 2–7 and weighted Hold’em shares also
have direct combinatorial checks.

Each fixture takes 48 independent seeds with 256 accepted samples per seed.
The test requires at least 42 intervals to contain the exact result and
the pooled sample mean to fall inside a bounded-mean interval at the combined
sample size. These thresholds are regression criteria for the frozen workload.
The source-bound evidence records the exact values and all 384 intervals.
