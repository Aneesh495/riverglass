# Public-history adaptation results

The paired study compared the frozen v2 policies with and without a window
of up to 16 prior hands. It completed 213,840 hands, split evenly between
history-enabled and control play. Each condition reused the same deals for
each pair of treatments. Intervals group mirrored games by the three
original training seeds.

No profile had a positive lower confidence bound in all three conditions.
Badacey benefited against the polarized opponent. No-limit Hold’em lost
value when the style switched. The measured cross-hand adaptation is
available in the arena and remains disabled in the workbench.

Each cell reports the change from turning on public history, shown as a
mean and 95% interval in the profile's wagering unit per hand.

| Profile | Call-heavy | Polarized | Mid-run style switch |
| --- | ---: | ---: | ---: |
| `27-single-nl` | +0.008 [-0.150, +0.166] | +0.014 [-0.120, +0.148] | +0.031 [-0.035, +0.097] |
| `27-triple-fl` | -0.151 [-0.538, +0.235] | +0.053 [-0.209, +0.314] | -0.056 [-0.368, +0.256] |
| `a5-triple-fl` | -0.008 [-0.120, +0.105] | -0.015 [-0.335, +0.305] | +0.020 [-0.385, +0.425] |
| `badacey-fl` | +0.016 [-0.192, +0.223] | +0.308 [+0.071, +0.544] | +0.145 [-0.125, +0.415] |
| `badeucy-fl` | +0.019 [-0.154, +0.192] | +0.076 [-0.031, +0.183] | +0.060 [-0.088, +0.207] |
| `badugi-fl` | +0.072 [-0.305, +0.449] | +0.023 [-0.016, +0.063] | +0.058 [-0.187, +0.304] |
| `courchevel-hilo-pl` | +0.075 [-0.172, +0.323] | +0.067 [-0.553, +0.687] | +0.182 [-0.182, +0.546] |
| `courchevel-pl` | -0.029 [-0.525, +0.467] | +0.135 [-0.418, +0.688] | +0.098 [-0.110, +0.307] |
| `crazy-pineapple-nl` | +0.143 [-1.664, +1.951] | +0.528 [-0.381, +1.436] | +0.309 [-1.021, +1.639] |
| `draw5-fl` | -0.002 [-0.147, +0.144] | +0.024 [-0.195, +0.244] | -0.003 [-0.050, +0.044] |
| `draw5-nl` | +0.012 [-0.142, +0.166] | +0.013 [-0.037, +0.063] | +0.011 [-0.068, +0.090] |
| `holdem-fl` | +0.083 [-0.087, +0.253] | +0.005 [-0.130, +0.139] | +0.012 [-0.069, +0.094] |
| `holdem-nl` | -0.454 [-1.976, +1.069] | -0.325 [-1.061, +0.411] | -0.478 [-0.584, -0.373] |
| `holdem-pl` | -0.098 [-0.727, +0.530] | +0.017 [-0.313, +0.348] | -0.111 [-0.249, +0.027] |
| `omaha4-hilo-fl` | +0.007 [-0.046, +0.061] | +0.089 [-0.062, +0.240] | +0.063 [-0.036, +0.162] |
| `omaha4-hilo-pl` | +0.039 [-0.008, +0.085] | +0.199 [-0.332, +0.729] | +0.102 [-0.113, +0.317] |
| `omaha4-pl` | -0.065 [-0.166, +0.036] | +0.179 [-0.492, +0.850] | +0.077 [-0.302, +0.455] |
| `omaha5-hilo-pl` | -0.011 [-0.045, +0.024] | +0.078 [-0.321, +0.477] | +0.049 [-0.340, +0.439] |
| `omaha5-pl` | -0.095 [-0.457, +0.267] | +0.390 [-0.339, +1.119] | +0.096 [-0.668, +0.859] |
| `omaha6-hilo-pl` | -0.025 [-0.070, +0.021] | -0.098 [-0.683, +0.486] | -0.174 [-1.150, +0.802] |
| `omaha6-pl` | -0.229 [-0.685, +0.227] | +0.135 [-0.259, +0.529] | -0.037 [-0.183, +0.109] |
| `pineapple-nl` | +0.170 [-1.106, +1.446] | +0.104 [-0.634, +0.842] | +0.115 [-0.785, +1.015] |
| `razz-fl` | -0.051 [-0.285, +0.183] | -0.052 [-0.446, +0.343] | +0.008 [-0.137, +0.153] |
| `short-nl` | -0.179 [-0.993, +0.635] | -0.117 [-0.806, +0.571] | -0.128 [-1.246, +0.991] |
| `stud5-fl` | -0.116 [-0.315, +0.082] | -0.148 [-0.430, +0.135] | -0.098 [-0.328, +0.132] |
| `stud7-fl` | -0.023 [-0.205, +0.159] | -0.102 [-0.657, +0.452] | -0.038 [-0.370, +0.294] |
| `stud7-hilo-fl` | +0.063 [-0.160, +0.287] | +0.041 [-0.239, +0.320] | +0.029 [-0.086, +0.145] |

## Sparse evidence and response to drift

The following unadjusted intervals are the ones that excluded zero in the
registered first-16 and post-switch windows. These windows are exploratory
and cover multiple profiles. They do not support a deployment claim.

| Profile | Condition | Window | Mean and interval |
| --- | --- | --- | ---: |
| `omaha6-hilo-pl` | call-heavy | cold | -0.161 [-0.318, -0.005] |
| `omaha4-hilo-pl` | polarized | cold | +0.823 [+0.493, +1.153] |
| `stud7-fl` | polarized | cold | +0.076 [+0.019, +0.132] |
| `courchevel-pl` | switch | after switch | +1.036 [+0.668, +1.405] |
| `omaha6-hilo-pl` | switch | cold | -0.161 [-0.318, -0.005] |

## Provenance

Evaluation executable source `a7906dfb002d1209cd50fd718423845fd75206ec`.
Frozen model source `93c3f56e41cf2e740d89efedf9b8deaee7f3ca26`.
The compressed per-hand evidence, model digests, complete seed summaries
and command exits are retained in `evidence/public-style-history-v1`.
The summary was recalculated from the paired streams and the
output hashes matched the saved manifest.

[Experiment plan](EXPERIMENT_PLAN.md) · [Paired correction study](RESULTS_V2.md)
