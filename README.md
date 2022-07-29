# Riverglass

Riverglass is an offline-first play-money poker workbench. The Go engine owns dealing, action legality, rank calculation, settlement and replay. A TypeScript frontend serves tables, manual play, range equity and action comparisons.

## Run locally

The project uses Go 1.25.6, TypeScript 7, Python 3 and Make. It has no Go module dependencies.

```sh
make build
make train
make serve
```

Open [the workbench](http://127.0.0.1:7310/). Start a table with one human seat to fill the others with bots. The host can invite additional humans by assigning more human seats. Use the manual editor to control every acting seat, or switch to Equity to analyze written ranges.

```sh
build/riverglass equity --in examples/weighted-holdem.json
```

The example enumerates three compatible deals. The first range wins with (20/22) share, or 90.9%. [Table rules](docs/RULES.md) describe the game and betting contracts. [Experiment plan](docs/EXPERIMENT_PLAN.md) describes the baseline matchup. [Build status](docs/BUILD_STATUS.md) records verified local behavior, failed comparisons and work remaining before a release.

Read the [architecture](docs/ARCHITECTURE.md) and [reproduction walkthroughs](docs/PROTOCOLS.md) for the observed behavior and evidence commands.

The [campaign results](docs/RESULTS.md) include all 27 profile comparisons and the source revision that ran them.
