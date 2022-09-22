import argparse
import hashlib
import itertools
import json
import pathlib
import re
import statistics
import subprocess

from evidence_files import dump, inventory, read, write_manifest
from learning_campaign import ROOT, SEEDS, command, interval, rows, run

PAIRS = 220
SWITCH = 110
WINDOW = 16
STYLES = ("call-heavy", "polarized", "switch")
WINDOWS = ("all", "cold", "after-switch")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def opponent(scenario, pair):
    return "polarized" if scenario == "polarized" or scenario == "switch" and pair >= SWITCH else "call-heavy"


def profile_windows(scenario, pair):
    yield "all"
    if pair < WINDOW:
        yield "cold"
    if scenario == "switch" and SWITCH <= pair < SWITCH + WINDOW:
        yield "after-switch"


def observed_differences(path, case, seed, profiles):
    adapted = rows(path / f"{case}-{seed}-history.jsonl.gz")
    none = rows(path / f"{case}-{seed}-control.jsonl.gz")
    count = dict.fromkeys(profiles, 0)
    totals = {name: {window: [0, 0.] for window in WINDOWS} for name in profiles}
    prior = None
    keys = ("profile", "trainingSeed", "dealSeed", "pair", "learnerSeat", "opponent", "unitChips")
    for active, control in zip(adapted, none, strict=True):
        require(all(active[k] == control[k] for k in keys), "matched rows disagree on deal or conditions")
        name = active["profile"]
        require(name in profiles, "unknown profile")
        i = count[name]
        count[name] += 1
        pair = i // 2
        unit = 4 if profiles[name]["limit"] == "fixed-limit" else 2
        require(active["opponent"] == opponent(case, pair) and active["unitChips"] == unit
                and active["trainingSeed"] == str(seed) and active["pair"] == pair and active["learnerSeat"] == i % 2,
                "wrong drift schedule, unit, or seat order")
        require(active["adapted"] is True and control["adapted"] is False
                and active.get("observedHands", 0) == min(pair, WINDOW)
                and control.get("observedHands", 0) == 0,
                "wrong number of public history hands")
        for row in (active, control):
            require(row["profileHead"] == name and row["stackBefore"] == 60
                    and type(row["stackAfter"]) is int and 0 <= row["stackAfter"] <= 120,
                    "invalid outcome or policy mapping")
        identity = (name, pair, active["dealSeed"])
        if i % 2 == 0:
            require(prior is None, "a mirrored pair was interrupted")
            prior = identity
        else:
            require(prior == identity, "seats did not share a mirrored deal")
            prior = None
        difference = (active["stackAfter"] - control["stackAfter"]) / unit
        for window in profile_windows(case, pair):
            target = totals[name][window]
            target[0] += 1
            target[1] += difference
    require(prior is None and all(n == PAIRS * 2 for n in count.values()), "incomplete adaptation comparison")
    return {name: {window: total / n for window, (n, total) in periods.items() if n}
            for name, periods in totals.items()}


def summarize(path, cases, profiles):
    results = {}
    for case in cases:
        seed_groups = [observed_differences(path, case, seed, profiles) for seed in SEEDS]
        windows = list(profile_windows(case, 0)) + (["after-switch"] if case == "switch" else [])
        results[case] = {name: {window: interval([seed[name][window] for seed in seed_groups])
                          for window in windows} for name in profiles}
    winning = [name for name in profiles if all(results[case][name]["all"]["low"] > 0 for case in cases)]
    return {"hands": len(profiles) * len(SEEDS) * PAIRS * 4 * len(cases),
            "scenarios": results, "consistentlyPositive": winning,
            "meanDescriptiveOnly": {case: statistics.fmean(row["all"]["mean"] for row in results[case].values())
                                    for case in cases}}


def main():
    options = argparse.ArgumentParser()
    options.add_argument("--run-id", required=True)
    options.add_argument("--model-root", type=pathlib.Path, required=True)
    options.add_argument("--evidence-root", type=pathlib.Path, default=ROOT / "evidence")
    options.add_argument("--engine", type=pathlib.Path, default=ROOT / "build/riverglass")
    args = options.parse_args()
    require(re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}", args.run_id), "invalid run ID")
    source = command("git", "rev-parse", "HEAD").strip()
    require(not command("git", "status", "--porcelain"), "use a clean checkout")
    info = command("go", "version", "-m", args.engine)
    require(f"vcs.revision={source}" in info and "vcs.modified=false" in info, "wrong executable source")
    require(command("git", "ls-remote", "origin", "refs/heads/main").split() == [source, "refs/heads/main"],
            "checkout is not the verified hosted main")
    models = args.model_root.resolve()
    require(read(models / "MANIFEST.json")["files"] == inventory(models), "training bundle manifest mismatch")
    require(read(models / "ACCEPTANCE.json")["completed"] is True, "training bundle is incomplete")
    path = args.evidence_root.resolve() / args.run_id
    path.mkdir(parents=True, exist_ok=False)
    profiles = {p["id"]: p for p in json.loads(command(args.engine, "variants"))["profiles"]}
    hashes = {}
    for seed in SEEDS:
        name = f"model-{seed}.json"
        with (models / name).open("rb") as f:
            hashes[name] = hashlib.file_digest(f, "sha256").hexdigest()
    dump(path / "SOURCE_INPUTS.json",
         {"commit": source, "engine": info, "modelSource": read(models / "SOURCE_INPUTS.json"),
          "models": hashes, "seeds": SEEDS, "pairs": PAIRS, "historyWindow": WINDOW,
          "switchPair": SWITCH, "dealSeedOffset": 131000, "scenarios": STYLES})
    try:
        plan = itertools.product(STYLES, SEEDS)
        for case, seed in plan:
            model = models / f"model-{seed}.json"
            base = [args.engine, "arena", "--model", model, "--seed", str(seed + 131000),
                    "--pairs", str(PAIRS), "--opponent", opponent(case, 0)]
            if case == "switch":
                base.extend(["--after-opponent", "polarized", "--switch-pair", str(SWITCH)])
            for label, extra in (("control", []), ("history", ["--adapt"])):
                run(path, path / "COMMANDS.jsonl", f"{case}-{seed}-{label}.jsonl.gz", [*base, *extra], compressed=True)
            print(f"{case} seed {seed}: paired comparison complete", flush=True)
        report = summarize(path, STYLES, profiles)
        dump(path / "SUMMARY.json", report)
        dump(path / "ACCEPTANCE.json", {"completed": True, "passed": len(report["consistentlyPositive"]) == len(profiles)})
        print(f"{report['hands']:,} hands. Positive across all styles: {report['consistentlyPositive']}", flush=True)
    except (ValueError, OSError, subprocess.SubprocessError, KeyError) as error:
        dump(path / "ACCEPTANCE.json", {"completed": False, "error": str(error)})
        raise
    finally:
        write_manifest(path)


if __name__ == "__main__":
    main()
