import argparse
import datetime
import json
import os
import pathlib
import platform
import re
import subprocess
import sys
import time

from evidence_files import SCHEMA, PROFILE_SETTINGS, SEEDS, dump, read, write_manifest

ROOT = pathlib.Path(__file__).resolve().parents[1]
ENGINE = ROOT / "build/riverglass"


def shell(args):
    return subprocess.run(args, cwd=ROOT, capture_output=True, text=True, timeout=30, check=True).stdout


class Campaign:
    def __init__(self, folder):
        self.folder = folder
        self.records = []
        self.started = time.monotonic()

    def run(self, name, command, timeout=100):
        options = dict(cwd=ROOT, timeout=timeout)
        began = time.monotonic()
        with (self.folder / name).open("wb") as output, (self.folder / (name + ".stderr")).open("wb") as errors:
            try:
                status = subprocess.run(command, stdout=output, stderr=errors, **options).returncode
            except subprocess.TimeoutExpired:
                status = 124
        self.records.append({"output": name, "argv": [str(part) for part in command],
                             "exitCode": status, "seconds": time.monotonic() - began})
        with (self.folder / "COMMANDS.jsonl").open("a") as f:
            f.write(json.dumps(self.records[-1], allow_nan=False) + "\n")
        with (self.folder / "resourcing.log").open("ab") as f:
            subprocess.run(["python3", "-B", "scripts/storage.py"], cwd=ROOT, stdout=f,
                           stderr=subprocess.STDOUT, timeout=15, check=True)
        if status:
            raise ValueError(f"command failed with status {status}. See {name}.stderr")

    def engine(self, name, *args):
        self.run(name, [str(ENGINE), *map(str, args)])

    def run_suite(self, settings):
        self.run("rules.log", ["make", "rules-check"])
        self.run("tests.log", ["make", "test"])
        self.run("workbench-load.log", ["python3", "-B", "scripts/workbench_load.py",
                                      "--out", str(self.folder / "workbench-load.json")])
        self.engine("registry.json", "variants")
        self.run("equity-coverage.log", ["make", "equity-coverage"])
        self.engine("equity.json", "equity", "--in", "examples/weighted-holdem.json")
        self.engine("smallgames.json", "solve-small", "--iterations", 25000)
        self.engine("demo-model.log", "train", "--seed", 1301, "--hands", 800, "--out", self.folder / "demo-model.json")
        for rotation in ("8-game", "horse", "dealers-choice"):
            self.engine(f"demo-{rotation}.log", "demo", "--model", self.folder / "demo-model.json",
                        "--rotation", rotation, "--out", self.folder / f"demo-{rotation}.json")
        raw = []
        for seed in SEEDS:
            model = self.folder / f"model-{seed}.json"
            self.engine(f"train-{seed}.log", "train", "--seed", seed, "--hands", settings["trainingHands"], "--out", model)
            self.engine(f"probe-{seed}.json", "probe-model", "--model", model, "--in", "examples/policy-probes.json")
            arena = f"arena-{seed}.jsonl"
            self.engine(arena, "arena", "--seed", seed + 7800, "--pairs", settings["pairs"], "--model", model)
            raw.append(str(self.folder / arena))
        self.run("arena-summary.log", ["python3", "-B", "scripts/arena_summary.py",
                 "--out", str(self.folder / "arena-summary.json"), *raw])

    def describe(self, profile):
        report = read(self.folder / "arena-summary.json")
        strength = [name for name, ranks in report.items() if ranks["passed"]]
        remaining = {f"G{number:02}": "unverified" for number in range(1, 21)}
        remaining.update(G08="passed", G13="passed", G19="passed")
        remaining["G14"] = "failed" if profile == "full" and len(strength) < len(report) else "unverified"
        dump(self.folder / "REQUIREMENTS.json", remaining)
        return {"accepted": False, "profile": profile, "completed": True,
                "profileStrengthPasses": sorted(strength), "seconds": time.monotonic() - self.started,
                "pending": [name for name, kind in remaining.items() if kind != "passed"]}


def main():
    cli = argparse.ArgumentParser()
    cli.add_argument("--run-id", required=True)
    cli.add_argument("--profile", choices=sorted(PROFILE_SETTINGS), default="diagnostic")
    args = cli.parse_args()
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,63}", args.run_id):
        cli.error("run ID must be a new simple directory name")
    if shell(["git", "status", "--porcelain"]):
        cli.error("campaign requires a clean source checkout")
    source = shell(["git", "rev-parse", "HEAD"]).strip()
    profile = args.profile
    settings = PROFILE_SETTINGS[profile]
    subprocess.run(["python3", "-B", "scripts/storage.py", "134217728"], cwd=ROOT, timeout=15, check=True)
    out = ROOT / "evidence" / args.run_id
    out.mkdir(parents=True, exist_ok=False)
    campaign = Campaign(out)
    try:
        hosted = None
        if profile == "full":
            line = shell(["git", "ls-remote", "origin", "refs/heads/main"])
            if line.split() != [source, "refs/heads/main"]:
                raise ValueError("full profile requires the verified hosted main revision")
            binary_info = shell(["go", "version", "-m", str(ENGINE)])
            if f"vcs.revision={source}" not in binary_info or "vcs.modified=false" not in binary_info:
                raise ValueError("full profile requires a binary built from the clean hosted revision")
            hosted = source
        dump(out / "SOURCE_INPUTS.json", {"schema": SCHEMA, "commit": source, "hostedMain": hosted,
                                         "tree": shell(["git", "ls-tree", "-r", source])})
        dump(out / "DATASETS.json", {"schema": SCHEMA, "profile": profile, "seeds": list(SEEDS),
                                    "settings": settings, "provenance": "seeded generated deals"})
        dump(out / "ENVIRONMENT.json", {"host": platform.platform(), "architecture": platform.machine(),
                                      "cpuCount": os.cpu_count(), "utc": datetime.datetime.now(datetime.timezone.utc).isoformat(),
                                      "toolchain": shell(["go", "version"]).strip()})
        campaign.run_suite(settings)
        summary = campaign.describe(profile)
        dump(out / "ACCEPTANCE.json", summary)
        write_manifest(out)
        verifier = ["python3", "-B", "scripts/verify_evidence.py", "--expected", source, "--bundle", str(out)]
        subprocess.run([*verifier, "--allow-incomplete"], cwd=ROOT, check=True, timeout=40)
        controls = subprocess.run(["python3", "-B", "scripts/negative_controls.py",
                                   "--expected", source, "--bundle", str(out)], cwd=ROOT, timeout=150, check=True)
        if profile == "full":
            return subprocess.run(verifier, cwd=ROOT, check=False, timeout=40).returncode
        return controls.returncode
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        if not (out / "ACCEPTANCE.json").exists():
            dump(out / "ACCEPTANCE.json", {"accepted": False, "completed": False, "profile": profile, "error": str(error)})
            write_manifest(out)
        print(f"campaign incomplete: {error} ({out})", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
