"""No-test packages are distinct from skipped acceptance tests."""
import json
from pathlib import Path
import tempfile
import unittest

from native import test_results


class NativeResultsTests(unittest.TestCase):
    def test_no_test_package_does_not_hide_a_real_skip(self):
        events = [{'Action': 'skip', 'Package': 'module/cmd/daemon'},
                  {'Action': 'skip', 'Package': 'module/store', 'Test': 'TestRealSQLite'}]
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / 'events.jsonl'
            path.write_text(''.join(json.dumps(event) + '\n' for event in events))
            _, _, skipped, no_tests = test_results(path, {'module/cmd/daemon'})
            self.assertEqual(no_tests, ['module/cmd/daemon'])
            self.assertEqual(skipped, [{'package': 'module/store', 'test': 'TestRealSQLite'}])
            _, _, unknown, _ = test_results(path, set())
            self.assertIn({'package': 'module/cmd/daemon', 'test': None}, unknown)


if __name__ == '__main__':
    unittest.main()
