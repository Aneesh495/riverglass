import argparse
import os
import pathlib
import shutil
import subprocess
import tempfile

from evidence_files import dump, read, write_manifest

ROOT = pathlib.Path(__file__).resolve().parents[1]


def change(path, update):
    value = read(path)
    update(value)
    path.unlink()
    dump(path, value)


def replace_demo(folder, update):
    change(folder / "demo-8-game.json", update)


def expected_failure(folder, name, expected, mutate, message, rehash=True):
    case = folder.parent / name
    shutil.copytree(folder, case, copy_function=os.link)
    try:
        mutate(case)
        if rehash:
            (case / "MANIFEST.json").unlink()
            write_manifest(case)
        cmd = ["python3", "-B", "scripts/verify_evidence.py", "--allow-incomplete",
               "--expected", expected, "--bundle", str(case)]
        result = subprocess.run(cmd, cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                text=True, timeout=30, check=False)
        if result.returncode != 1 or message not in result.stderr:
            raise ValueError(f"control {name} returned {result.returncode}: {result.stderr}")
        diagnostic = result.stderr.splitlines()[0]
        print(f"{name}: rejected ({diagnostic})")
        return {"control": name, "exitCode": result.returncode, "diagnostic": diagnostic, "argv": cmd}
    finally:
        shutil.rmtree(case)


def source_mismatch(folder):
    change(folder / "SOURCE_INPUTS.json", lambda data: data.update(commit="0" * 40))


def corrupt(folder):
    path = folder / "equity.json"
    path.unlink()
    path.write_bytes(b"{broken")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--expected", required=True)
    parser.add_argument("--bundle", type=pathlib.Path, required=True)
    opts = parser.parse_args()
    options = [
        ("wrong-rank", lambda root: replace_demo(root, lambda xs: xs[12]["view"]["settlement"]["pots"][0].update(primaryWinners=[2])),
         "incorrect Omaha high/low rankings", True),
        ("wrong-hole-count", lambda root: replace_demo(root, lambda xs: xs[12]["view"]["seats"][0]["hole"].pop()),
         "wrong Omaha hole-card count", True),
        ("forged-award", lambda root: replace_demo(root, lambda xs: xs[12]["view"]["settlement"]["pots"][1]["awards"].__setitem__(2, 99)),
         "incorrect chip awards", True),
        ("wrong-rotation", lambda root: replace_demo(root, lambda xs: xs[6].update(leg=0)),
         "wrong rotation switch", True),
        ("wrong-model-map", lambda root: change(root / "model-1301.json", lambda model: model["heads"].pop("razz-fl")),
         "invalid trained model mapping", True),
        ("forged-probe", lambda root: change(root / "probe-1301.json",
                                           lambda probe: probe["profiles"][0].update(drawingDecisions=999)),
         "frozen profile probe", True),
        ("forged-latency", lambda root: change(root / "workbench-load.json",
                                             lambda load: load["summary"]["read"].update(p95Ms=0)),
         "workbench latency summary disagrees", True),
        ("changed-source", source_mismatch, "source commit differs", True),
        ("corruption", corrupt, "manifest mismatch", False),
        ("missing-artifact", lambda root: (root / "rules.log").unlink(), "rules.log", True),
        ("failed-replay", lambda root: replace_demo(root, lambda xs: xs[0]["replay"]["decisions"][0].update(seat=99)),
         "returned non-zero exit status", True),
    ]
    with tempfile.TemporaryDirectory(dir=opts.bundle.resolve().parent) as tmp:
        base = pathlib.Path(tmp) / "input"
        shutil.copytree(opts.bundle.resolve(), base, copy_function=os.link)
        observed = [expected_failure(base, name, opts.expected, mutate, reason, rehash)
                    for name, mutate, reason, rehash in options]
    dump(opts.bundle.resolve().parent / (opts.bundle.name + "-controls.json"), observed)


if __name__ == "__main__":
    main()
