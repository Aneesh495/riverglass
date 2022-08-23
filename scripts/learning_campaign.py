import argparse
import gzip
import hashlib
import itertools
import json
import os
import pathlib
import platform
import re
import select
import statistics
import subprocess
import time

from evidence_files import decode, dump, write_manifest

REVISION = "riverglass-policy-v2"
SEEDS = (2303, 2311, 2333)
PAIRS = 1000
TRAINING = 6000
ROOT = pathlib.Path(__file__).resolve().parents[1]
FAMILIES = {
    "Hold’em": ("holdem-nl", "holdem-pl", "holdem-fl"),
    "Short Deck": ("short-nl",),
    "Omaha": ("omaha4-hilo-fl", "omaha4-hilo-pl", "omaha4-pl", "omaha5-hilo-pl", "omaha5-pl", "omaha6-hilo-pl", "omaha6-pl"),
    "Courchevel": ("courchevel-hilo-pl", "courchevel-pl"),
    "Seven-card Stud": ("stud7-fl", "stud7-hilo-fl"),
    "Five-card Stud": ("stud5-fl",),
    "Razz": ("razz-fl",),
    "Five-card Draw": ("draw5-fl", "draw5-nl"),
    "2–7 Draw": ("27-single-nl", "27-triple-fl"),
    "A–5 Draw": ("a5-triple-fl",),
    "Badugi": ("badugi-fl",),
    "Split Draw": ("badacey-fl", "badeucy-fl"),
    "Pineapple": ("pineapple-nl", "crazy-pineapple-nl"),
}


def command(*args):
    return subprocess.run(args, cwd=ROOT, text=True, capture_output=True,
                          check=True, timeout=20).stdout


def run(raw, commands, label, argv, compressed=False):
    before = time.monotonic()
    if compressed:
        with (raw / (label + ".stderr")).open("wb") as error:
            with subprocess.Popen(argv, cwd=ROOT, stdout=subprocess.PIPE, stderr=error) as proc:
                deadline = time.monotonic() + 200
                try:
                    with gzip.GzipFile(raw / label, "wb", mtime=0) as out:
                        written = 0
                        while True:
                            remaining = deadline - time.monotonic()
                            if remaining <= 0 or not select.select([proc.stdout], [], [], remaining)[0]:
                                raise ValueError(f"arena deadline exceeded: {label}")
                            chunk = os.read(proc.stdout.fileno(), 64 << 10)
                            if not chunk:
                                break
                            written += len(chunk)
                            if written > 22_000_000:
                                raise ValueError(f"arena output over budget: {label}")
                            out.write(chunk)
                    status = proc.wait(timeout=max(1, deadline-time.monotonic()))
                except BaseException:
                    proc.kill()
                    raise
    else:
        with (raw / (label + ".log")).open("wb") as output:
            status = subprocess.run(argv, stdout=output, stderr=subprocess.STDOUT, cwd=ROOT, timeout=180).returncode
    with commands.open("a") as stream:
        stream.write(json.dumps({"label": label, "argv": list(map(str, argv)), "exit": status,
                                 "seconds": time.monotonic()-before}) + "\n")
    if status:
        raise ValueError(f"{label} failed with status {status}")


def rows(path):
    max_rows = sum(map(len, FAMILIES.values())) * PAIRS * 2
    with gzip.open(path, "rt") as stream:
        for index, row in enumerate(stream):
            if index >= max_rows:
                raise ValueError(f"unexpected extra row in {path.name}")
            yield decode(row)


def paired_returns(left, right, profiles, seed):
    total = {name: [0, 0.] for name in profiles}
    counts = dict.fromkeys(profiles, 0)
    prior = None
    for a, b in zip(rows(left), rows(right), strict=True):
        name = a["profile"]
        key = (name, a["trainingSeed"], a["pair"], a["learnerSeat"], a["dealSeed"])
        mirror = (name, a["pair"], a["dealSeed"])
        if not (a["trainingSeed"] == str(seed)
                and key == (b["profile"], b["trainingSeed"], b["pair"], b["learnerSeat"], b["dealSeed"])
                and a["profileHead"] == b["profileHead"] == name in profiles
                and not a.get("anchorOnly") and b.get("anchorOnly") is True):
            raise ValueError(f"invalid paired experiment key: {key}")
        index = counts[name]
        if a["pair"] != index//2 or a["learnerSeat"] != index % 2:
            raise ValueError("seed group is missing a mirrored seat")
        if index % 2 == 0:
            if prior is not None:
                raise ValueError("unclosed mirrored pair")
            prior = mirror
        else:
            if prior != mirror:
                raise ValueError("mirror seats used different deals")
            prior = None
        counts[name] += 1
        unit = 4 if profiles[name]["limit"] == "fixed-limit" else 2
        for i, row in enumerate((a, b)):
            if not (row["unitChips"] == unit and row["stackBefore"] == 60
                    and type(row["stackAfter"]) is int and 0 <= row["stackAfter"] <= 120
                    and row["opponent"] == "balanced" and row["adapted"] is False):
                raise ValueError("illegal seed group units or match conditions")
            total[name][i] += (row["stackAfter"]-row["stackBefore"])/unit
    if prior is not None or any(n != PAIRS*2 for n in counts.values()):
        raise ValueError("short evaluation workload")
    return {name: (a/counts[name], b/counts[name]) for name, (a,b) in total.items()}


def interval(groups):
    center = statistics.fmean(groups)
    radius = 4.302652729696142 * statistics.stdev(groups) / (3**.5)
    return {"mean": center, "low": center-radius, "high": center+radius, "seedMeans": groups}


def summarize(raw, profiles):
    per_seed = [paired_returns(raw / f"learned-{seed}.jsonl.gz", raw / f"anchor-{seed}.jsonl.gz",
                               profiles, seed) for seed in SEEDS]
    result = {}
    for name in profiles:
        scores, anchor = zip(*(group[name] for group in per_seed))
        trained = interval(list(scores))
        result[name] = {"trained": trained, "anchor": interval(list(anchor)),
            "lift": interval([a-b for a,b in zip(scores,anchor,strict=True)]),
            "strengthPass": trained["mean"] >= .05 and trained["low"] > 0}
    families = {}
    for family, names in FAMILIES.items():
        aggregate = interval([statistics.fmean(group[name][0] for name in names) for group in per_seed])
        families[family] = {"aggregate": aggregate, "profiles": list(names),
            "strengthPass": (aggregate["mean"] >= .05 and aggregate["low"] > 0
                             and all(result[name]["strengthPass"] for name in names))}
    return {"learnedHands": len(profiles)*PAIRS*2*len(SEEDS), "controlHands": len(profiles)*PAIRS*2*len(SEEDS),
            "profiles": result, "families": families}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--run-id", required=True)
    parser.add_argument("--evidence-root", type=pathlib.Path, default=ROOT/"evidence")
    parser.add_argument("--engine", type=pathlib.Path, default=ROOT/"build/riverglass")
    args = parser.parse_args()
    if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}", args.run_id):
        parser.error("invalid run ID")
    source = command("git","rev-parse","HEAD").strip()
    if command("git","status","--porcelain"):
        parser.error("use a clean checkout")
    info = command("go","version","-m",args.engine)
    if f"vcs.revision={source}" not in info or "vcs.modified=false" not in info:
        parser.error("build the engine from the same clean checkout")
    if command("git","ls-remote","origin","refs/heads/main").split() != [source,"refs/heads/main"]:
        parser.error("the clean revision must be the verified hosted main")
    raw = args.evidence_root.resolve()/args.run_id
    raw.mkdir(parents=True,exist_ok=False)
    with args.engine.open("rb") as engine:
        digest = hashlib.file_digest(engine,"sha256").hexdigest()
    profiles = {p["id"]:p for p in decode(command(args.engine,"variants"))["profiles"]}
    names = list(itertools.chain.from_iterable(FAMILIES.values()))
    if len(names) != len(set(names)) or set(names) != set(profiles):
        raise ValueError("family map and profile registry disagree")
    dump(raw/"SOURCE_INPUTS.json", {"commit":source,"engineSHA256":digest,
                                   "toolchain":info,"host":platform.platform()})
    dump(raw/"DATASETS.json", {"synthetic":True,"policy":REVISION,"seeds":SEEDS,
                             "handsPerProfile":TRAINING,"pairsPerSeed":PAIRS,"dealSeedOffset":90000,
                             "families":FAMILIES})
    commands=raw/"COMMANDS.jsonl"
    try:
        for seed in SEEDS:
            path=raw/f"model-{seed}.json"
            run(raw,commands,f"training-{seed}", [args.engine,"train","--policy",REVISION,
                "--hands",str(TRAINING),"--seed",str(seed),"--out",path])
            model=decode(path.read_text())
            if (model["revision"]!=REVISION or int(model["seed"])!=seed or model["handsPerProfile"]!=TRAINING
                or set(model["heads"])!=set(profiles)
                or any(head["updates"]<1 for head in model["heads"].values())):
                raise ValueError(f"invalid trained checkpoint from seed {seed}")
            base=[args.engine,"arena","--model",path,"--seed",str(90000+seed),"--pairs",str(PAIRS)]
            run(raw,commands,f"learned-{seed}.jsonl.gz",base,compressed=True)
            run(raw,commands,f"anchor-{seed}.jsonl.gz",[*base,"--anchor-only"],compressed=True)
            print(f"Training seed {seed}: {len(profiles)*PAIRS*2:,} learned and control hands each",flush=True)
        summary=summarize(raw,profiles)
        dump(raw/"SUMMARY.json",summary)
        winners=[name for name,value in summary["profiles"].items() if value["strengthPass"]]
        print(f"{summary['learnedHands']:,} learned hands and {summary['controlHands']:,} control hands. Strength passes: {winners}",flush=True)
        dump(raw/"ACCEPTANCE.json",{"completed":True,"policyStrengthPassed":len(winners)==len(profiles)})
    except Exception as error:
        dump(raw/"ACCEPTANCE.json",{"completed":False,"error":str(error)})
        raise
    finally:
        write_manifest(raw)


if __name__ == "__main__":
    main()
