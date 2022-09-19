# Paired-correction study

The recovered run completed 162,000 learned-policy hands and 162,000 matched fallback-control hands across the same recurring profiles. Each profile has 6,000 hands per group. The interval reflects the three independent training seeds. Returns are in the profile's wagering unit per hand.

Only No-Limit 2–7 Single Draw cleared the predeclared requirement of a mean gain above 0.05 and a lower interval bound above zero. No family passed its full profile requirements. The experimental policy remains available for evaluation.

| Profile | Learned mean | Learned 95% interval | Fallback mean | Strength test |
| --- | ---: | ---: | ---: | --- |
| `27-single-nl` | +0.4921 | [+0.2173, +0.7669] | -0.0024 | Pass |
| `27-triple-fl` | -0.0707 | [-0.2121, +0.0708] | +0.0125 | Below threshold |
| `a5-triple-fl` | -0.2234 | [-0.4290, -0.0179] | +0.0224 | Below threshold |
| `badacey-fl` | -0.4527 | [-1.4547, +0.5494] | +0.0058 | Below threshold |
| `badeucy-fl` | +0.0257 | [-0.9361, +0.9874] | -0.0046 | Below threshold |
| `badugi-fl` | -1.4786 | [-2.5230, -0.4342] | +0.0770 | Below threshold |
| `courchevel-hilo-pl` | -0.3653 | [-1.1601, +0.4296] | +0.1022 | Below threshold |
| `courchevel-pl` | +0.0617 | [-0.1296, +0.2530] | +0.1411 | Below threshold |
| `crazy-pineapple-nl` | -1.1380 | [-2.6991, +0.4231] | +0.0408 | Below threshold |
| `draw5-fl` | -0.1482 | [-0.3579, +0.0616] | -0.0060 | Below threshold |
| `draw5-nl` | -0.3339 | [-0.6296, -0.0382] | -0.0173 | Below threshold |
| `holdem-fl` | +0.1157 | [-0.0834, +0.3147] | -0.0063 | Below threshold |
| `holdem-nl` | +0.0233 | [-0.2560, +0.3027] | -0.0013 | Below threshold |
| `holdem-pl` | -0.0272 | [-0.3007, +0.2462] | -0.0078 | Below threshold |
| `omaha4-hilo-fl` | +0.0235 | [-0.1176, +0.1647] | +0.0205 | Below threshold |
| `omaha4-hilo-pl` | -0.3316 | [-0.6988, +0.0356] | +0.0977 | Below threshold |
| `omaha4-pl` | -0.0572 | [-0.4763, +0.3618] | +0.0726 | Below threshold |
| `omaha5-hilo-pl` | +0.0001 | [-0.3574, +0.3576] | +0.0997 | Below threshold |
| `omaha5-pl` | -0.2604 | [-0.9532, +0.4324] | +0.1062 | Below threshold |
| `omaha6-hilo-pl` | -0.0565 | [-0.5479, +0.4349] | +0.1929 | Below threshold |
| `omaha6-pl` | -0.1293 | [-0.7623, +0.5036] | +0.2132 | Below threshold |
| `pineapple-nl` | -0.7554 | [-1.8427, +0.3319] | +0.0133 | Below threshold |
| `razz-fl` | +0.0315 | [-0.1287, +0.1917] | +0.0152 | Below threshold |
| `short-nl` | -0.5039 | [-1.8438, +0.8359] | +0.0477 | Below threshold |
| `stud5-fl` | +0.0689 | [-0.1714, +0.3091] | +0.0073 | Below threshold |
| `stud7-fl` | -0.0289 | [-0.7120, +0.6542] | -0.0062 | Below threshold |
| `stud7-hilo-fl` | +0.2553 | [-0.3637, +0.8743] | -0.0174 | Below threshold |

The executable came from commit `93c3f56e41cf2e740d89efedf9b8deaee7f3ca26`. The retained compressed evidence under `evidence/paired-learning-v2` includes the raw hands, paired control records, three learned checkpoints and build digest. The summary was recomputed from the compressed rows and checked against the manifest after the connection was restored.

[Experiment plan](EXPERIMENT_PLAN.md) · [Build status](BUILD_STATUS.md)
