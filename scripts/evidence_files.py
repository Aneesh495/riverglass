import hashlib
import json
import math
import pathlib
import os
import tempfile
import stat

SCHEMA = "riverglass-evidence-2"
PROFILE_SETTINGS = {
    "diagnostic": {"trainingHands": 50, "pairs": 10},
    "full": {"trainingHands": 10000, "pairs": 1000},
}
SEEDS = (1301, 1307, 1319)


def dump(path, data):
    payload = (json.dumps(data, indent=2, sort_keys=True, allow_nan=False) + "\n").encode("utf-8")
    if path.is_symlink():
        raise ValueError("unsupported evidence output symlink")
    mode = stat.S_IMODE(path.stat().st_mode) if path.exists() else 0o600
    temporary = None
    try:
        with tempfile.NamedTemporaryFile(dir=path.parent, prefix=path.name + ".", suffix=".tmp", delete=False) as out:
            temporary = pathlib.Path(out.name)
            out.write(payload)
            out.flush()
            os.fsync(out.fileno())
        os.chmod(temporary, mode)
        temporary.replace(path)
    finally:
        if temporary is not None:
            temporary.unlink(missing_ok=True)


def reject_constant(value):
    raise ValueError(f"nonfinite JSON number {value}")


def finite_float(text):
    number = float(text)
    if not math.isfinite(number):
        reject_constant(text)
    return number


def unique_fields(pairs):
    fields = {}
    for key, value in pairs:
        if key in fields:
            raise ValueError(f"duplicate evidence field {key!r}")
        fields[key] = value
    return fields


def decode(text):
    return json.loads(text, parse_constant=reject_constant,
                      parse_float=finite_float, object_pairs_hook=unique_fields)


def read(path):
    if path.is_symlink() or not path.is_file() or path.stat().st_size > 8_000_000:
        raise ValueError(f"unsupported evidence input {path.name}")
    return decode(path.read_text())


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def inventory(directory):
    files = {}
    for path in sorted(directory.iterdir()):
        if path.is_symlink() or not path.is_file():
            raise ValueError(f"unsupported bundle entry {path.name}")
        if path.name == "MANIFEST.json":
            continue
        size = path.stat().st_size
        if size > 25_000_000:
            raise ValueError(f"oversized evidence {path.name}")
        files[path.name] = {"size": size, "sha256": digest(path)}
    return files


def write_manifest(directory):
    dump(directory / "MANIFEST.json", {"schema": SCHEMA, "files": inventory(directory)})
