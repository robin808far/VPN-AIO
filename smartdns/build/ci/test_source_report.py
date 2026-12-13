"""A changed source must fail while preserving failure report hashes."""
import hashlib
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

import reports
import source


class SourceReportTests(unittest.TestCase):
    def test_repository_manifest_uses_current_p0a_manifest_not_historical_one(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            module = root / 'smartdns'
            module.mkdir()
            (root / 'docs/smartdns').mkdir(parents=True)
            (module / 'example.go').write_text('package example\n')
            (module / 'SHA256SUMS.p0a-ci-20261213').write_text('historical manifest\n')
            final_manifest = module / 'SHA256SUMS.p0a-final-20261213'
            final_manifest.write_text('')

            files = source.snapshot(root)
            relative_manifest = 'smartdns/SHA256SUMS.p0a-final-20261213'
            final_manifest.write_text(source.manifest({
                path: digest for path, digest in files.items() if path != relative_manifest
            }))
            report = root / 'reports'
            with patch.object(sys, 'argv', ['source.py', 'write', str(root), str(report)]):
                source.main()

            current = json.loads((report / 'source.json').read_text())['files']
            self.assertIn('smartdns/SHA256SUMS.p0a-ci-20261213', current)
            self.assertIn(relative_manifest, current)

    def test_source_mutation_keeps_failure_artifact_and_hashes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'smartdns').mkdir()
            (root / 'docs/smartdns').mkdir(parents=True)
            path = root / 'smartdns/example.go'
            path.write_text('package example\n')
            report = root / 'reports'
            with patch.object(sys, 'argv', ['source.py', 'write', str(root), str(report)]):
                source.main()
            path.write_text('package changed\n')
            with patch.object(sys, 'argv', ['source.py', 'verify', str(root), str(report)]):
                with self.assertRaises(ValueError):
                    source.main()
            (report / 'commit.txt').write_text('fixture-commit\n')
            (report / 'source-verification.rc').write_text('1\n')
            with patch.object(sys, 'argv', ['reports.py', str(report), 'fixture-commit', 'native']):
                self.assertEqual(reports.main(), 1)
            verdict = json.loads((report / 'report-verification.json').read_text())
            self.assertEqual(verdict['status'], 'FAIL')
            self.assertIn('source binding', verdict['failures'])
            for line in (report / 'SHA256SUMS').read_text().splitlines():
                digest, name = line.split('  ', 1)
                self.assertEqual(digest, hashlib.sha256((report / name).read_bytes()).hexdigest())


if __name__ == '__main__':
    unittest.main()
