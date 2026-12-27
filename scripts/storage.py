import os
import pathlib
import shutil
import stat
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
PROJECT_CEILING = 5_000_000_000

def _raise_scan_error(error):
    raise error

def usage(root):
    total = 0
    links = set()
    for directory, dirs, names in os.walk(root, followlinks=False, onerror=_raise_scan_error):
        for name in names + dirs:
            try:
                entry = pathlib.Path(directory, name).lstat()
            except FileNotFoundError:
                # Room and build writers can rename a temporary file after
                # the directory listing has been read.
                continue
            # Directory symlinks appear in dirs, although os.walk does not visit them.
            if stat.S_ISDIR(entry.st_mode):
                continue
            if (entry.st_dev, entry.st_ino) in links:
                continue
            links.add((entry.st_dev, entry.st_ino))
            total += max(entry.st_size, entry.st_blocks * 512)
    return total

if __name__ == "__main__":
    if len(sys.argv) > 1 and sys.argv[1] in ("-h", "--help"):
        print("Usage: storage.py [GROWTH_BOUND]")
        print("Report project storage usage and the device free space.")
        raise SystemExit(0)
    try:
        growth = int(sys.argv[1]) if len(sys.argv) > 1 else 0
    except ValueError:
        raise SystemExit("expected a nonnegative growth bound")
    if growth < 0:
        raise SystemExit("expected a nonnegative growth bound")
    root = pathlib.Path(os.environ.get("RIVERGLASS_STORAGE_ROOT", ROOT)).resolve()
    if not root.is_dir():
        raise SystemExit(f"storage root must be a directory: {root}")
    try:
        project = usage(root)
        disk = shutil.disk_usage(root)
    except OSError as error:
        raise SystemExit(f"storage scan failed: {error}") from None
    print(f"project={project} device_used={disk.used} device_free={disk.free} growth_bound={growth}")
    if project + growth > PROJECT_CEILING:
        raise SystemExit("project storage ceiling reached")
    if growth > disk.free:
        raise SystemExit("insufficient available storage for the requested growth bound")
