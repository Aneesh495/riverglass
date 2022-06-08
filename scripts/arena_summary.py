import argparse
import collections
import json
import math
import pathlib
import statistics

T_CRITICAL_3 = 4.302652729696142

def group(rows):
    seeds = collections.defaultdict(list)
    for row in rows:
        delta = (row["stackAfter"] - row["stackBefore"]) / row["unitChips"]
        seeds[row["trainingSeed"]].append(delta)
    counts = {seed: len(values) for seed, values in seeds.items()}
    means = {seed: statistics.mean(values) for seed, values in seeds.items()}
    samples = list(means.values())
    if len(samples) != 3:
        raise ValueError("expected three independent seed groups")
    mean = statistics.mean(samples)
    radius = statistics.stdev(samples) * T_CRITICAL_3 / math.sqrt(3)
    return {"counts": counts, "seedMeans": means, "mean": mean, "low": mean-radius,
            "high": mean+radius, "margin": 0.05, "passed": mean >= 0.05 and mean-radius > 0}

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("raw", type=pathlib.Path, nargs="+")
    parser.add_argument("--out", type=pathlib.Path, required=True)
    args = parser.parse_args()
    rows = collections.defaultdict(list)
    for source in args.raw:
        with source.open() as stream:
            for row in map(json.loads, stream):
                rows[row["profile"]].append(row)
    report = {key: group(grouped) for key, grouped in sorted(rows.items())}
    args.out.write_text(json.dumps(report, indent=2, allow_nan=False) + "\n")

if __name__ == "__main__":
    main()
