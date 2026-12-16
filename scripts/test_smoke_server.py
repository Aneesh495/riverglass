import pathlib
import stat
import select
import sys
import tempfile
import unittest
from unittest.mock import patch

from smoke_http import server


class SmokeServerTest(unittest.TestCase):
    def setUp(self):
        context = tempfile.TemporaryDirectory()
        self.addCleanup(context.cleanup)
        self.root = pathlib.Path(context.name)

    def engine(self, script):
        binary = self.root / "engine"
        binary.write_text(f"#!{sys.executable}\n" + script)
        binary.chmod(stat.S_IRUSR | stat.S_IXUSR)
        return binary

    def test_incomplete_address_reports_startup_timeout(self):
        binary = self.engine(
            "import sys, time\n"
            "sys.stdout.write('Riverglass listening at http://127.0.0.1:8')\n"
            "sys.stdout.flush()\n"
            "time.sleep(0.5)\n"
            "print('080', flush=True)\n"
        )
        wait = select.select
        with patch("smoke_http.select.select", side_effect=lambda r, w, x, timeout: wait(r, w, x, min(timeout, 0.15))):
            with self.assertRaisesRegex(RuntimeError, "did not listen on loopback"):
                with server(binary, self.root / "rooms"):
                    self.fail("an incomplete address must not be used")

    def test_complete_address_can_arrive_in_separate_writes(self):
        binary = self.engine(
            "import sys, time\n"
            "sys.stdout.write('Riverglass listening at ')\n"
            "sys.stdout.flush()\n"
            "time.sleep(0.05)\n"
            "print('http://127.0.0.1:8080', flush=True)\n"
        )
        with server(binary, self.root / "rooms") as port:
            self.assertEqual(port, 8080)


if __name__ == "__main__":
    unittest.main()
