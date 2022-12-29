import hashlib
import json
import pathlib
import subprocess
import tempfile

from smoke_http import ROOT, server


def main():
    evidence = ROOT / "build/browser-evidence"
    evidence.mkdir(parents=True, exist_ok=True)
    engine = ROOT / "build/riverglass"
    with tempfile.TemporaryDirectory(dir=ROOT / "build") as folder:
        checkpoint = pathlib.Path(folder) / "model.json"
        subprocess.run([engine, "train", "--hands", "50", "--seed", "391", "--out", checkpoint],
                       cwd=ROOT, timeout=30, check=True)
        with server(engine, pathlib.Path(folder) / "rooms", checkpoint) as port:
            subprocess.run(["node", "scripts/smoke_browser.cjs", f"http://127.0.0.1:{port}", evidence],
                           cwd=ROOT, timeout=240, check=True)

    trace_path = evidence / "browser-smoke.json"
    trace = json.loads(trace_path.read_text())
    trace["source"] = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
    trace["sourceModified"] = bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT))
    trace["engineBuild"] = subprocess.check_output(["go", "version", "-m", engine], cwd=ROOT, text=True)
    with engine.open("rb") as binary:
        trace["engineSha256"] = hashlib.file_digest(binary, "sha256").hexdigest()
    trace_path.write_text(json.dumps(trace, indent=2) + "\n")


if __name__ == "__main__":
    main()
