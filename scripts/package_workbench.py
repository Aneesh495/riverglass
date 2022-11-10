import argparse
import gzip
import hashlib
import io
import json
import pathlib
import subprocess
import tarfile
import tempfile

from smoke_http import ROOT, open_table, request, server


def command(args):
    return subprocess.run(args, cwd=ROOT, capture_output=True, text=True, check=True, timeout=15).stdout


def compiled_source(engine):
    info = command(["go", "version", "-m", engine])
    settings = dict(line.strip().removeprefix("build\t").split("=", 1)
                    for line in info.splitlines() if line.strip().startswith("build\t") and "=" in line)
    revision = command(["git", "rev-parse", "HEAD"]).strip()
    if settings.get("vcs.revision") != revision or settings.get("vcs.modified") != "false":
        raise ValueError("preview packaging requires an executable built from the clean checked-out revision")
    return revision, settings["GOOS"], settings["GOARCH"]


def write_archive(archive, files):
    with archive.open("wb") as output, gzip.GzipFile(filename="", mode="wb", fileobj=output, mtime=0) as compressed:
        with tarfile.open(mode="w", fileobj=compressed) as tar:
            for name, content in sorted(files.items()):
                info = tarfile.TarInfo(name)
                info.size = len(content)
                info.mode = 0o755 if name == "riverglass" else 0o644
                tar.addfile(info, io.BytesIO(content))


def test_archive(archive, files, folder):
    with tarfile.open(archive, "r:gz") as tar:
        if set(tar.getnames()) != set(files) or len(tar.getmembers()) != len(files):
            raise ValueError("unexpected package inventory")
        for member in tar:
            expected = files[member.name]
            if not member.isfile() or member.size != len(expected) or tar.extractfile(member).read() != expected:
                raise ValueError(f"package member differs from source: {member.name}")
        tar.extractall(folder, filter="data")
    with server(folder / "riverglass", folder / "rooms", folder / "model.json", folder / "web") as port:
        if b"Riverglass" not in request(port, "/") or len(request(port, "/api/registry")["profiles"]) != 27:
            raise ValueError("packaged workbench did not serve the compiled frontend and registry")
        route, token, opened = open_table(port, "holdem-nl", mode="play")
        finished = request(port, route, {"version": opened["version"], "command": "act",
                           "action": {"move": "fold"}}, token)
        if finished["view"]["phase"] != "complete" or "/holdem-nl " not in finished["botPolicy"]:
            raise ValueError("packaged trained bot table did not settle a hand")


def main():
    cli = argparse.ArgumentParser()
    cli.add_argument("--destination", type=pathlib.Path, default=ROOT / "build/packages")
    args = cli.parse_args()
    engine = ROOT / "build/riverglass"
    source, system, architecture = compiled_source(engine)
    destination = args.destination.resolve()
    destination.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=destination) as location:
        folder = pathlib.Path(location)
        model = folder / "model.json"
        command([engine, "train", "--hands", "800", "--seed", "1301", "--out", model])
        assets = ["index.html", "style.css", "app.js", "contracts.js"]
        paths = {"riverglass": engine, "model.json": model, "README.md": ROOT / "docs/PACKAGE.md"}
        paths.update({f"web/{asset}": ROOT / "web/dist" / asset for asset in assets})
        files = {name: path.read_bytes() for name, path in paths.items()}
        hashes = {name: {"bytes": len(content), "sha256": hashlib.sha256(content).hexdigest()}
                  for name, content in files.items()}
        manifest = {"source": source, "kind": "preview", "os": system, "architecture": architecture,
                    "model": {"revision": "riverglass-policy-v1", "seed": 1301, "handsPerProfile": 800},
                    "files": hashes}
        files["MANIFEST.json"] = (json.dumps(manifest, indent=2, sort_keys=True) + "\n").encode()
        archive = folder / f"riverglass-preview-{system}-{architecture}.tar.gz"
        write_archive(archive, files)
        test_archive(archive, files, folder / "extracted")
        with archive.open("rb") as stream:
            digest = hashlib.file_digest(stream, "sha256").hexdigest()
        archive.replace(destination / archive.name)
        print(f"{destination / archive.name} ({source}, sha256 {digest})")


if __name__ == "__main__":
    main()
