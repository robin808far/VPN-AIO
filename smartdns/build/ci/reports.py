"""Fail closed on missing results, then hash all retained redacted reports."""
import hashlib
import json
from pathlib import Path
import sys


def main():
    report, commit, mode = Path(sys.argv[1]), sys.argv[2], sys.argv[3]
    required = ['source.json', 'source.sha256', 'commit.txt', 'source-verification.rc']
    if mode == 'native':
        required += ['native-result.json', 'native-environment.json', 'root-owner-result.json',
                     'tests.stdout', 'tests.stderr', 'vet.stdout', 'vet.stderr', 'build.stdout', 'build.stderr']
    elif mode == 'scanners':
        required += ['scanner-result.json', 'scanner-versions.json', 'tool-provenance.json',
                      'vulndb-provenance.json', 'scanner-rules.json', 'semgrep.json', 'gitleaks.json', 'govulncheck.stdout']
    else:
        raise ValueError('unsupported report gate')
    missing = [name for name in required if not (report / name).is_file()]
    failures = []
    if (report / 'source-verification.rc').is_file() and (report / 'source-verification.rc').read_text().strip() != '0':
        failures.append('source binding')
    if not missing:
        if mode == 'native':
            native = json.loads((report / 'native-result.json').read_text())
            owner = json.loads((report / 'root-owner-result.json').read_text())
            if native['status'] != 'PASS' or native['SQLiteCGO'] != 'PASS' or owner['status'] != 'PASS':
                failures.append('native acceptance')
        else:
            scan = json.loads((report / 'scanner-result.json').read_text())
            if {s['name'] for s in scan['scanners']} != {'govulncheck', 'semgrep', 'gitleaks'} or any(
                    s['status'] != 'PASS' for s in scan['scanners']):
                failures.append('scanner acceptance')
        if (report / 'commit.txt').read_text().strip() != commit:
            failures.append('commit binding')
    result = {'commit': commit, 'missing': missing, 'failures': failures,
              'status': 'PASS' if not missing and not failures else 'FAIL'}
    (report / 'report-verification.json').write_text(json.dumps(result, indent=2) + '\n')
    files = sorted(p for p in report.rglob('*') if p.is_file() and p.name != 'SHA256SUMS')
    (report / 'SHA256SUMS').write_text(''.join(
        f'{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.relative_to(report).as_posix()}\n' for p in files))
    print(json.dumps(result))
    return 0 if result['status'] == 'PASS' else 1


if __name__ == '__main__':
    sys.exit(main())
