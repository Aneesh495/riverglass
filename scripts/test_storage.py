import os
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import storage


class StorageUsageTest(unittest.TestCase):
    def test_file_removed_after_listing_and_hard_link(self):
        with tempfile.TemporaryDirectory() as path:
            root = pathlib.Path(path)
            stable = root / "snapshot.json"
            stable.write_bytes(b"{}")
            os.link(stable, root / "snapshot-link")
            temporary = root / ".write-snapshot"
            temporary.write_bytes(b"{}")
            walk = os.walk

            def enumerate_then_remove(*args, **kwargs):
                for entry in walk(*args, **kwargs):
                    temporary.unlink()
                    yield entry

            stat = stable.stat()
            with patch.object(storage.os, "walk", enumerate_then_remove):
                self.assertEqual(storage.usage(root), max(stat.st_size, stat.st_blocks * 512))

    def test_cli_rejects_a_non_directory_storage_root(self):
        with tempfile.TemporaryDirectory() as path:
            root = pathlib.Path(path) / "snapshot.json"
            root.write_text("{}")
            result = subprocess.run(
                [sys.executable, storage.__file__],
                env={**os.environ, "RIVERGLASS_STORAGE_ROOT": str(root)},
                capture_output=True, text=True, timeout=10,
            )
            self.assertNotEqual(result.returncode, 0, result.stdout)
            self.assertIn("storage root must be a directory", result.stderr)
            self.assertEqual(result.stdout, "")

    def test_scan_io_error_is_not_an_empty_project(self):
        with tempfile.TemporaryDirectory() as path:
            def fail_scan(*args, onerror=None, **kwargs):
                if onerror:
                    onerror(PermissionError("cannot read storage directory"))
                return iter(())
            with patch.object(storage.os, "walk", fail_scan):
                with self.assertRaisesRegex(PermissionError, "cannot read storage directory"):
                    storage.usage(path)

    def test_counts_symlinks_by_their_own_size_without_following_targets(self):
        with tempfile.TemporaryDirectory() as path, tempfile.TemporaryDirectory() as outside:
            root = pathlib.Path(path)
            target = pathlib.Path(outside)
            (target / "payload").write_bytes(b"x" * 4096)
            file_link = root / "file-link"
            dir_link = root / "directory-link"
            file_link.symlink_to(target / "payload")
            dir_link.symlink_to(target, target_is_directory=True)
            sizes = [entry.lstat() for entry in (file_link, dir_link)]
            self.assertEqual(storage.usage(root), sum(
                max(info.st_size, info.st_blocks * 512) for info in sizes
            ))


if __name__ == "__main__":
    unittest.main()
