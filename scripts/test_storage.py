import os
import pathlib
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


if __name__ == "__main__":
    unittest.main()
