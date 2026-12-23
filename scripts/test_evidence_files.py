import pathlib
import tempfile
import unittest

from evidence_files import decode, read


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


if __name__ == "__main__":
    unittest.main()
