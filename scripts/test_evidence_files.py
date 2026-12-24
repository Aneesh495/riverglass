import pathlib
import tempfile
import unittest
from unittest.mock import patch

from evidence_files import decode, read, dump


class EvidenceInputTests(unittest.TestCase):
    def test_duplicate_keys_and_nonfinite_exponents_are_invalid(self):
        for source in ('{"x":1,"x":2}', '{"nested":{"x":1,"x":2}}',
                       '{"x":1e999}', '[-1e999]', '{"x":NaN}'):
            with self.subTest(source=source), self.assertRaises(ValueError):
                decode(source)

    def test_finite_values_and_separate_objects_remain_valid(self):
        self.assertEqual(decode('[{"x":1},{"x":1.25e2}]'), [{"x":1},{"x":125}])

    def test_directory_is_not_a_supported_evidence_file(self):
        with tempfile.TemporaryDirectory() as path:
            with self.assertRaisesRegex(ValueError, "unsupported evidence input"):
                read(pathlib.Path(path))

    def test_evidence_dump_leaves_previous_receipt_if_replacement_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            root=pathlib.Path(directory)
            target=root/"receipt.json"
            dump(target,{"earlier":1})
            target.chmod(0o600)
            before=target.read_bytes()
            with patch.object(pathlib.Path,"replace",side_effect=OSError("simulated replacement failure")):
                with self.assertRaisesRegex(OSError,"replacement failure"):
                    dump(target,{"later":2})
            self.assertEqual(target.read_bytes(),before)
            self.assertEqual(sorted(p.name for p in root.iterdir()),["receipt.json"])
            dump(target,{"later":2})
            self.assertEqual(read(target),{"later":2})
            self.assertEqual(target.stat().st_mode & 0o777,0o600)


if __name__ == "__main__":
    unittest.main()
