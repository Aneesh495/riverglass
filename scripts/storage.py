import os
import pathlib
import shutil
import sys

ROOT = pathlib.Path(__file__).resolve().parents[1]
PROJECT_CEILING = 5_000_000_000
DEVICE_CEILING = 400_000_000_000

def usage(root):
    total = 0
    links = set()
    for directory, _, names in os.walk(root, followlinks=False):
        for name in names:
            entry = pathlib.Path(directory, name).lstat()
            if (entry.st_dev, entry.st_ino) in links:
                continue
            links.add((entry.st_dev, entry.st_ino))
            total += max(entry.st_size, entry.st_blocks * 512)
    return total

if __name__ == "__main__":
    growth = int(sys.argv[1]) if len(sys.argv) > 1 else 0
    if growth < 0:
        raise SystemExit("expected a nonnegative growth bound")
    root = pathlib.Path(os.environ.get("RIVERGLASS_STORAGE_ROOT", ROOT)).resolve()
    project = usage(root)
    device = shutil.disk_usage(root).used
    print(f"project={project} device_used={device} growth_bound={growth}")
    if project + growth > PROJECT_CEILING or device + growth > DEVICE_CEILING:
        raise SystemExit("project or device storage ceiling reached")
