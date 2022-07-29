# Campaign results

The clean hosted run completed 162,000 hands across 27 game profiles with 6,000 hands per profile. Each comparison uses three independently trained checkpoints and mirrored deals. The interval uses the three seed-level averages. Units are big blinds for no-limit and pot-limit games and big bets for fixed-limit games.

Both five-card draw profiles exceeded the +0.05 target and kept a lower interval bound above zero. The other profiles did not clear that threshold. The rule, rotation and evidence checks completed. Full acceptance failed its strength gate and other required work remains open.

| Profile | Units per hand | 95% interval | Strength test |
| --- | ---: | ---: | --- |
| `27-single-nl` | +0.1895 | [-0.3598, +0.7388] | Below threshold |
| `27-triple-fl` | -0.1158 | [-0.3625, +0.1309] | Below threshold |
| `a5-triple-fl` | -0.2311 | [-0.2619, -0.2003] | Below threshold |
| `badacey-fl` | -0.1482 | [-0.4298, +0.1334] | Below threshold |
| `badeucy-fl` | -0.1122 | [-0.3925, +0.1682] | Below threshold |
| `badugi-fl` | -0.2242 | [-0.2323, -0.2160] | Below threshold |
| `courchevel-hilo-pl` | -1.4914 | [-5.5931, +2.6103] | Below threshold |
| `courchevel-pl` | -0.4921 | [-0.6663, -0.3178] | Below threshold |
| `crazy-pineapple-nl` | -0.5888 | [-1.4870, +0.3094] | Below threshold |
| `draw5-fl` | +0.1025 | [+0.0301, +0.1750] | Pass |
| `draw5-nl` | +0.1410 | [+0.0029, +0.2791] | Pass |
| `holdem-fl` | -0.1365 | [-0.5333, +0.2603] | Below threshold |
| `holdem-nl` | -0.2511 | [-1.3837, +0.8815] | Below threshold |
| `holdem-pl` | -0.6847 | [-1.4611, +0.0916] | Below threshold |
| `omaha4-hilo-fl` | -0.2680 | [-0.3642, -0.1717] | Below threshold |
| `omaha4-hilo-pl` | -1.5602 | [-5.6772, +2.5568] | Below threshold |
| `omaha4-pl` | -0.4816 | [-0.9603, -0.0029] | Below threshold |
| `omaha5-hilo-pl` | -1.0062 | [-2.8084, +0.7960] | Below threshold |
| `omaha5-pl` | -0.4915 | [-0.7325, -0.2505] | Below threshold |
| `omaha6-hilo-pl` | -0.8587 | [-0.9898, -0.7276] | Below threshold |
| `omaha6-pl` | -0.6132 | [-1.2038, -0.0227] | Below threshold |
| `pineapple-nl` | -0.2765 | [-0.8135, +0.2605] | Below threshold |
| `razz-fl` | -0.1626 | [-0.1820, -0.1431] | Below threshold |
| `short-nl` | -0.5453 | [-1.3976, +0.3070] | Below threshold |
| `stud5-fl` | -0.1003 | [-0.6428, +0.4421] | Below threshold |
| `stud7-fl` | -0.0551 | [-0.5593, +0.4491] | Below threshold |
| `stud7-hilo-fl` | +0.0265 | [-0.1414, +0.1945] | Below threshold |

## Provenance

- Executable source was commit `d722190434f5a4dfbc8075ca1601a9836803cbc5`.
- Three seed groups were 1301, 1307 and 1319.
- Independent checks replayed selected hands from the three complete rotations and rejected 9 intentionally altered evidence bundles.
- Evidence archive SHA-256 is `3a69384cfc7a541503f19a7e7a92c27c3d5f998899c3b2a789aed86ef13a2a4e`.

[Hosted run](https://github.com/Aneesh495/riverglass-poker/actions/runs/46078637291) · [Experiment plan](EXPERIMENT_PLAN.md) · [Build status](BUILD_STATUS.md)
