import argparse
import math
import pathlib
import statistics
import subprocess
import sys
import tempfile

from audit_poker import audit_side_pot
from evidence_files import SCHEMA, PROFILE_SETTINGS, SEEDS, decode, dump, inventory, read

ROOT = pathlib.Path(__file__).resolve().parents[1]


def run(args):
    result = subprocess.run(args, cwd=ROOT, capture_output=True, text=True, timeout=15, check=True)
    return result.stdout


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def check_source(bundle, expected):
    source = read(bundle / "SOURCE_INPUTS.json")
    require(source["commit"] == expected, "source commit differs from trusted commit")
    require(run(["git", "rev-parse", "HEAD"]).strip() == expected, "checkout differs from trusted commit")
    entries = run(["git", "ls-tree", "-r", expected])
    require(source["tree"] == entries, "tracked tree does not match trusted source")
    dirty = run(["git", "status", "--porcelain", "--untracked-files=no"])
    require(not dirty, "source checkout has tracked modifications")


def read_arena(bundle, profiles, pairs):
    averages = {name: [] for name in profiles}
    for seed in SEEDS:
        counts = {name: 0 for name in profiles}
        totals = {name: 0.0 for name in profiles}
        prior = None
        with (bundle / f"arena-{seed}.jsonl").open() as stream:
            for line in stream:
                row = decode(line)
                name = row["profile"]
                require(name in profiles and name == row["profileHead"], "invalid arena model mapping")
                idx = counts[name]
                counts[name] += 1
                unit = 4 if profiles[name]["limit"] == "fixed-limit" else 2
                require(row["trainingSeed"] == str(seed) and row["opponent"] == "balanced"
                        and row["adapted"] is False and row["pair"] == idx // 2
                        and row["learnerSeat"] == idx % 2 and row["unitChips"] == unit,
                        "arena row violates match conditions")
                require(row["stackBefore"] == 60 and type(row["stackAfter"]) is int
                        and 0 <= row["stackAfter"] <= 120 and 1 <= row["decisions"] <= 350,
                        "illegal stack or decision count in arena row")
                require(row["dealSeed"].isdigit(), "invalid deal seed")
                identity = (name, row["pair"], row["dealSeed"])
                if idx % 2 == 0:
                    require(prior is None, "incomplete mirrored pair")
                    prior = identity
                else:
                    require(prior == identity, "mirror seats used different deals")
                    prior = None
                totals[name] += (row["stackAfter"] - 60) / unit
        require(prior is None and all(count == 2 * pairs for count in counts.values()),
                "incomplete arena workload")
        for name in profiles:
            averages[name].append(totals[name] / counts[name])
    saved = read(bundle / "arena-summary.json")
    passes = []
    for name, measures in averages.items():
        mean = statistics.fmean(measures)
        radius = math.sqrt(sum((x - mean)**2 for x in measures) / 6) * 4.302652729696142
        values = saved[name]
        require(values["counts"] == {str(seed): 2 * pairs for seed in SEEDS}
                and all(abs(values["seedMeans"][str(seed)] - measure) < 1e-10
                        for seed, measure in zip(SEEDS, measures, strict=True)),
                "saved arena grouping disagrees with raw outcomes")
        for key, number in (("mean", mean), ("low", mean - radius), ("high", mean + radius)):
            require(abs(values[key] - number) < 1e-10, "saved arena interval disagrees with raw outcomes")
        passed = mean >= .05 and mean - radius > 0
        require(values["passed"] is passed and values["margin"] == .05, "wrong arena verdict")
        if passed:
            passes.append(name)
    return passes


def check_model(path, profiles, seed, hands):
    checkpoint = read(path)
    require(checkpoint["revision"] == "riverglass-policy-v1" and checkpoint["seed"] == str(seed)
            and checkpoint["handsPerProfile"] == hands and set(checkpoint["heads"]) == set(profiles),
            "invalid trained model mapping or identity")
    for head in checkpoint["heads"].values():
        values = head["weights"] + [head["value"]]
        require(head["updates"] > 0 and len(values) == 8 and all(len(row) == 12 for row in values)
                and all(math.isfinite(x) and abs(x) <= 50 for row in values for x in row),
                "invalid model features, parameters, or update count")


def check_policy_probes(bundle, profiles, engine, seed):
    filename = f"probe-{seed}.json"
    cases = "examples/policy-probes.json"
    saved = read(bundle / filename)
    require(saved.get("trainingSeed") == str(seed) and saved.get("modelRevision") == "riverglass-policy-v1"
            and saved.get("cases") == read(ROOT / cases), "probe used the wrong checkpoint or frozen cases")
    rows = saved["profiles"]
    require(len(rows) == len(profiles) and {row["profile"] for row in rows} == set(profiles),
            "missing profile in frozen model probe")
    for row in rows:
        p = profiles[row["profile"]]
        require(row["bettingDecisions"] > 0 and row["decisions"] == row["bettingDecisions"] + row["drawingDecisions"]
                and 0 < row["learnedChanges"] <= row["decisions"]
                and (row["drawingDecisions"] > 0) == (p["family"] == "draw" or "pineapple" in p["id"]),
                "frozen profile probe did not demonstrate legal phase-specific learned changes")
    replayed = decode(run([str(engine), "probe-model", "--in", cases, "--model", str(bundle / f"model-{seed}.json")]))
    require(saved == replayed, "frozen profile probe differs from checkpoint inference replay")


def check_walkthrough(directory, registry, engine):
    selected = {}
    counts = {}
    for rotation in registry["rotations"]:
        key = rotation["id"]
        rows = read(directory / f"demo-{key}.json")
        length = rotation["handsPerLeg"]
        legs = rotation["legs"]
        require(len(rows) == len(legs) * length, f"incomplete {key} rotation")
        stacks = rows[0]["replay"]["setup"]["stacks"]
        for number, hand in enumerate(rows):
            leg, offset = divmod(number, length)
            profile = legs[leg]
            view = hand["view"]
            setup = hand["replay"]["setup"]
            require(hand["hand"] == number and hand["leg"] == leg and hand["offset"] == offset
                    and setup["profile"] == profile and view["profile"]["id"] == profile,
                    f"wrong rotation switch at {key} hand {number + 1}")
            require(hand["modelHead"] == profile, "wrong walkthrough model routing")
            require(setup["stacks"] == stacks and setup["button"] == number % len(stacks)
                    and view["phase"] == "complete", "broken rotation stack carry, button, or hand lifecycle")
            after = [seat["stack"] for seat in view["seats"]]
            require(sum(stacks) == sum(after) and min(after) >= 0, "walkthrough chip stock changed")
            if key == "8-game" and leg == 2 and offset == 0:
                require(hand["play"] == "scripted-split-pot", "missing side-pot exercise")
                audit_side_pot(view, stacks)
                selected["omaha-split-side-pot"] = hand
            else:
                require(hand["play"] == "learned", "unexpected scripted rotation decision")
                if offset == 0:
                    selected.setdefault(profile, hand)
            stacks = after
        if key == "8-game":
            require(any(event.get("move") == "discard" for hand in rows[:length]
                        for event in hand["view"]["events"]), "8-Game did not exercise a draw")
            require(any(event["kind"] == "exposed" for hand in rows[3*length:6*length]
                        for event in hand["view"]["events"]), "8-Game did not expose stud cards")
        counts[key] = len(rows)
    with tempfile.TemporaryDirectory() as tmp:
        path = pathlib.Path(tmp) / "hand.json"
        for name, hand in selected.items():
            dump(path, hand["replay"])
            replay = decode(run([str(engine), "replay", "--in", str(path), "--seat", "-1"]))
            require(replay == hand["view"], f"replayed view differs for {name}")
    return counts, len(selected)


def check_equity_coverage(bundle):
    names = ("holdem-nl", "short-nl", "omaha4-hilo-pl", "courchevel-pl",
             "razz-fl", "27-single-nl", "badacey-fl", "crazy-pineapple-nl")
    exact_counts = (3, 406, 40, 126, 70, 3, 6, 903)
    groups = {name: {} for name in names}
    radius = math.sqrt(math.log(40) / 512)
    for line in (bundle / "equity-coverage.log").read_text().splitlines():
        if "sampled-equity " not in line:
            continue
        name, seed, draws, count, exact, mean, low, high = line.split("sampled-equity ", 1)[1].split()
        require(name in groups and seed not in groups[name] and int(draws) == 256
                and int(count) == exact_counts[names.index(name)], "invalid grouped equity allocation")
        truth, estimate, lower, upper = map(float, (exact, mean, low, high))
        require(0 < truth < 1 and 0 <= estimate <= 1
                and math.isclose(lower, max(0, estimate - radius), abs_tol=1e-12)
                and math.isclose(upper, min(1, estimate + radius), abs_tol=1e-12),
                "invalid sampled equity interval")
        groups[name][seed] = (truth, estimate, lower <= truth <= upper)
    result = {}
    for i, (name, trials) in enumerate(groups.items()):
        seeds = {str(510071 + 97 * i + 2029 * j) for j in range(48)}
        require(set(trials) == seeds, "missing frozen equity seed")
        truth = {x[0] for x in trials.values()}
        covered = sum(x[2] for x in trials.values())
        require(len(truth) == 1 and covered >= 42 and
                abs(next(iter(truth)) - statistics.fmean(x[1] for x in trials.values())) <= radius / math.sqrt(48),
                "sampled equity coverage or grouped mean missed the declared bound")
        result[name] = covered
    return result


def check_workbench_load(bundle):
    load = read(bundle / "workbench-load.json")
    sizes = {"read": 240, "write": 24, "analysis": 4, "reconnect": 12}
    limits = {"read": 500, "write": 500, "analysis": 7500, "reconnect": 500}
    require(load["tables"] == 12 and len(load["requests"]) == sum(sizes.values()),
            "incomplete workbench traffic")
    for row in load["requests"]:
        require(row["kind"] in sizes and type(row["table"]) is int and 0 <= row["table"] < 12
                and type(row["durationNanos"]) is int and row["durationNanos"] > 0,
                "invalid workbench timing trace")
    for kind, count in sizes.items():
        matching = [row for row in load["requests"] if row["kind"] == kind]
        require(len(matching) == count, "incomplete workbench traffic group")
        for table in range(12):
            statuses = sorted(row["status"] for row in matching if row["table"] == table)
            expected = {"read": [200] * 20, "write": [200, 422],
                        "analysis": [200] if table < 4 else [], "reconnect": [200]}
            require(statuses == expected[kind], "incorrect workbench request or conflict outcome")
        durations = sorted(row["durationNanos"] for row in matching)
        p50 = durations[(count + 1) // 2 - 1] * 1e-6
        p95 = durations[(95 * count + 99) // 100 - 1] * 1e-6
        saved = load["summary"][kind]
        require(saved["requests"] == count and saved["limitMs"] == limits[kind]
                and math.isclose(saved["p50Ms"], p50) and math.isclose(saved["p95Ms"], p95)
                and p95 <= limits[kind], "workbench latency summary disagrees with trace or budget")
    return {kind: load["summary"][kind]["p95Ms"] for kind in sizes}


def verify(bundle, expected, engine):
    manifest = read(bundle / "MANIFEST.json")
    require(manifest == {"schema": SCHEMA, "files": inventory(bundle)}, "manifest mismatch")
    check_source(bundle, expected)
    plan = read(bundle / "DATASETS.json")
    cfg = PROFILE_SETTINGS.get(plan.get("profile"))
    require(cfg is not None and plan["settings"] == cfg and plan["seeds"] == list(SEEDS)
            and plan["schema"] == SCHEMA, "unknown evidence protocol")
    source = read(bundle / "SOURCE_INPUTS.json")
    require(plan["profile"] != "full" or source["hostedMain"] == expected, "missing hosted main identity")
    stored_registry = read(bundle / "registry.json")
    require(stored_registry == decode(run([str(engine), "variants"])), "registry disagrees with the trusted engine")
    profiles = {profile["id"]: profile for profile in stored_registry["profiles"]}
    require(len(profiles) == 27, "missing variants")
    check_model(bundle / "demo-model.json", profiles, 1301, 800)
    for seed in SEEDS:
        check_model(bundle / f"model-{seed}.json", profiles, seed, cfg["trainingHands"])
        check_policy_probes(bundle, profiles, engine, seed)
    rules = (bundle / "rules.log").read_text()
    for line in ("high compared 2598960 hands", "short-high compared 376992 hands"):
        require(line in rules, f"missing exhaustive rank workload: {line}")
    samples = [line.split("checked ", 1)[1].split()[0]
               for line in rules.splitlines() if "checked " in line and "transitions across 27 profiles" in line]
    require(len(samples) == 1 and int(samples[0]) >= 100_000, "incomplete transition stress sweep")
    commands = [decode(line) for line in (bundle / "COMMANDS.jsonl").read_text().splitlines()]
    command_outputs = ["rules.log","tests.log","workbench-load.log","registry.json","equity-coverage.log","equity.json","smallgames.json","demo-model.log",
                       "demo-8-game.log","demo-horse.log","demo-dealers-choice.log"]
    for seed in SEEDS:
        command_outputs.extend((f"train-{seed}.log", f"probe-{seed}.json", f"arena-{seed}.jsonl"))
    command_outputs.append("arena-summary.log")
    require([row["output"] for row in commands] == command_outputs and all(row["exitCode"] == 0 for row in commands),
            "missing command or failed evidence generation")
    latency = check_workbench_load(bundle)
    coverage_groups = check_equity_coverage(bundle)
    equity = read(bundle / "equity.json")
    require(equity["exact"] is True and equity["deals"] == 3
            and abs(equity["seats"][0]["share"]["mean"] - 20 / 22) < 1e-12, "wrong weighted sample oracle")
    games = read(bundle / "smallgames.json")
    require({row["game"] for row in games} == {"kuhn", "community-split", "exposed-stud", "private-draw"}
            and all(row["iterations"] == 25000 and 0 <= row["nashConv"] < .01 for row in games),
            "missing or unconverged small-game result")
    for game in games:
        strategy = game["strategy"]
        require(len(strategy) == game["informationSets"] and
                len({entry["key"] for entry in strategy}) == len(strategy), "incomplete strategy export")
        for entry in strategy:
            probabilities = entry["probabilities"]
            require(entry["player"] in (0, 1) and len(entry["actions"]) == len(probabilities) and probabilities
                    and all(0 <= value <= 1 for value in probabilities)
                    and abs(math.fsum(probabilities) - 1) < 1e-10, "invalid information-set strategy")
    require(len(read(bundle / "ENVIRONMENT.json")["toolchain"]) > 0, "missing toolchain record")
    passes = read_arena(bundle, profiles, cfg["pairs"])
    rotations, replays = check_walkthrough(bundle, stored_registry, engine)
    report = read(bundle / "ACCEPTANCE.json")
    coverage = read(bundle / "REQUIREMENTS.json")
    expected = {f"G{i:02}": "unverified" for i in range(1, 21)}
    expected.update(G08="passed", G13="passed", G19="passed")
    if plan["profile"] == "full" and len(passes) < len(profiles):
        expected["G14"] = "failed"
    require(coverage == expected and report["pending"] == [k for k, v in coverage.items() if v != "passed"]
            and report["profileStrengthPasses"] == sorted(passes) and report["completed"] is True
            and report["accepted"] is False and report["profile"] == plan["profile"],
            "evidence coverage or acceptance verdict disagrees with the verified workload")
    return {"profile": plan["profile"], "hands": len(SEEDS) * 2 * cfg["pairs"] * len(profiles),
            "profilePasses": sorted(passes), "rotations": rotations, "replays": replays, "workbenchP95Ms": latency, "equityCoverageGroups": coverage_groups}


def main():
    cli = argparse.ArgumentParser()
    cli.add_argument("--bundle", type=pathlib.Path, required=True)
    cli.add_argument("--expected", required=True)
    cli.add_argument("--engine", type=pathlib.Path, default=ROOT / "build/riverglass")
    cli.add_argument("--allow-incomplete", action="store_true")
    args = cli.parse_args()
    try:
        result = verify(args.bundle.resolve(), args.expected, args.engine.resolve())
        print(result)
        if result["profile"] == "full" and not args.allow_incomplete:
            raise ValueError("evidence verified, but required acceptance gates remain open")
    except (OSError, ValueError, KeyError, IndexError, TypeError, subprocess.SubprocessError) as error:
        print(f"verification failed: {error}", file=sys.stderr)
        raise SystemExit(1) from error


if __name__ == "__main__":
    main()
