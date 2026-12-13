"""Report canaries must stay out of artifacts, including failure output."""
import json
from pathlib import Path
import tempfile
import unittest

from redaction import retain_output
from scan import valid_leak_report


class RedactionTests(unittest.TestCase):
    def test_failed_test_and_stderr_do_not_retain_canary(self):
        canary = 'PRIVATE_FIXTURE_CANARY'
        raw = (json.dumps({'Action': 'output', 'Package': 'module/store', 'Output': canary}) + '\n' +
               json.dumps({'Action': 'fail', 'Package': 'module/store', 'Test': 'TestSQL'}) + '\n').encode()
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            retain_output(root / 'tests.stdout', raw, 'go-test')
            retain_output(root / 'tests.stderr', canary.encode(), 'metadata')
            bodies = ''.join(path.read_text() for path in root.iterdir())
            self.assertNotIn(canary, bodies)
            self.assertIn('TestSQL', bodies)
            self.assertIn('sha256', bodies)

    def test_leak_report_requires_list_and_typed_members(self):
        self.assertTrue(valid_leak_report([]))
        for invalid in [{}, False, None, [False], [{}], [{'File': 1}]]:
            self.assertFalse(valid_leak_report(invalid))


if __name__ == '__main__':
    unittest.main()
