"""Regression checks for exact secret dispositions; no scanner/network needed."""
import hashlib
import tempfile
import unittest
from pathlib import Path

from scan import classify_leaks


class LeakPolicyTests(unittest.TestCase):
    def test_exact_reviewed_digest_and_new_credential_in_same_file(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            path = root / 'evidence.json'
            digest = hashlib.sha256(b'public source bytes').hexdigest()
            path.write_text('{"sourceSHA256": {"credentials.go": "' + digest + '"}}\n')
            finding = {'File': str(path), 'StartLine': 1, 'EndLine': 1,
                       'RuleID': 'generic-api-key', 'Secret': digest, 'Match': 'not retained'}
            policy = [{'path': 'evidence.json', 'line': 1, 'endLine': 1,
                       'rule': 'generic-api-key', 'fileSHA256': hashlib.sha256(path.read_bytes()).hexdigest(),
                       'valueSHA256': hashlib.sha256(digest.encode()).hexdigest(),
                       'valueType': 'source_file_sha256', 'reason': 'Reviewed source digest'}]
            clean = classify_leaks([finding], policy, root)
            self.assertEqual(clean[0]['disposition'], 'FALSE_POSITIVE')
            self.assertEqual(clean[0]['Secret'], 'REDACTED')
            self.assertEqual(clean[0]['Match'], 'REDACTED')
            for field in ['Secret', 'RuleID', 'StartLine', 'EndLine']:
                changed = dict(finding, **{field: {'Secret': 'unreviewed', 'RuleID': 'other',
                                                  'StartLine': 2, 'EndLine': 2}[field]})
                self.assertEqual(classify_leaks([changed], policy, root)[0]['disposition'], 'OPEN')
            path.write_text(path.read_text() + 'changed\n')
            self.assertEqual(classify_leaks([finding], policy, root)[0]['disposition'], 'OPEN')

    def test_unlisted_file_and_hex_credential_are_not_allowed(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            path = root / 'config.json'
            path.write_text('{}\n')
            finding = {'File': str(path), 'StartLine': 1, 'EndLine': 1,
                       'RuleID': 'generic-api-key', 'Secret': hashlib.sha256(b'unreviewed fixture').hexdigest()}
            self.assertEqual(classify_leaks([finding], [], root)[0]['disposition'], 'OPEN')


if __name__ == '__main__':
    unittest.main()
