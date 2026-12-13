"""Run all three scanners; never print source snippets or secret values."""
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import tempfile
import shutil
import hashlib
from datetime import datetime, timezone
from redaction import retain_output


def capture(name, argv, cwd, report, env):
    started = time.time()
    started_utc = datetime.now(timezone.utc).isoformat()
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        try:
            p = subprocess.run(argv, cwd=cwd, env=env, stdout=out, stderr=err, timeout=600)
            code, timed_out = p.returncode, False
        except subprocess.TimeoutExpired:
            code, timed_out = 124, True
        out.seek(0); err.seek(0)
        output, error = out.read(), err.read()
        # govulncheck JSON is parsed separately; it contains public advisory and
        # callgraph identifiers, not source snippets. All other text is hashed.
        if name == 'govulncheck':
            (report / (name + '.stdout')).write_bytes(output)
        else:
            retain_output(report / (name + '.stdout'), output)
        retain_output(report / (name + '.stderr'), error)
    return {'name': name, 'argv': argv, 'rc': code, 'timedOut': timed_out, 'startedUTC': started_utc,
            'endedUTC': datetime.now(timezone.utc).isoformat(),
             'elapsedSeconds': round(time.time() - started, 3)}


def classify_leaks(findings, reviewed, root):
    """Match one reviewed value/location/file digest; emit no original value."""
    clean = []
    for hit in findings:
        path = Path(hit['File'])
        path = path if path.is_absolute() else root / path
        try:
            relative = path.resolve().relative_to(root.resolve()).as_posix()
            file_digest = hashlib.sha256(path.read_bytes()).hexdigest()
        except (ValueError, OSError):
            relative, file_digest = 'outside-source', None
        value_digest = hashlib.sha256(hit.get('Secret', '').encode()).hexdigest()
        match = next((item for item in reviewed if item['path'] == relative and
                      item['line'] == hit['StartLine'] and item['endLine'] == hit['EndLine'] and
                      item['rule'] == hit['RuleID'] and item['fileSHA256'] == file_digest and
                      item['valueSHA256'] == value_digest), None)
        item = {'File': relative, 'StartLine': hit['StartLine'], 'EndLine': hit['EndLine'],
                'RuleID': hit['RuleID'], 'Secret': 'REDACTED', 'Match': 'REDACTED',
                'disposition': 'FALSE_POSITIVE' if match else 'OPEN'}
        if match:
            item.update(reason=match['reason'], valueType=match['valueType'])
        clean.append(item)
    return clean


def valid_leak_report(value):
    return isinstance(value, list) and all(isinstance(hit, dict) and all(
        isinstance(hit.get(key), str) for key in ['File', 'RuleID', 'Secret']) and all(
        type(hit.get(key)) is int and hit[key] > 0 for key in ['StartLine', 'EndLine']) for hit in value)


def main():
    root, tools, report = map(lambda p: Path(p).resolve(), sys.argv[1:])
    report.mkdir(parents=True, exist_ok=True)
    module = root / 'smartdns'
    env = dict(os.environ, GOWORK='off', GOTOOLCHAIN='local', CGO_ENABLED='1',
               SEMGREP_SEND_METRICS='off', SEMGREP_ENABLE_VERSION_CHECK='0',
               SEMGREP_SEND_ERROR_REPORTS='0', GOTELEMETRY='off')
    for key in ['GITHUB_TOKEN', 'GH_TOKEN', 'SEMGREP_APP_TOKEN', 'SEMGREP_TOKEN']:
        env.pop(key, None)
    versions = {}
    for name, argv in {
        'govulncheck': [str(tools / 'govulncheck'), '-version'],
        'semgrep': [str(tools / 'venv/bin/semgrep'), '--version'],
        'gitleaks': [str(tools / 'gitleaks'), 'version'],
    }.items():
        p = subprocess.run(argv, env=env, capture_output=True, text=True, timeout=60)
        versions[name] = {'argv': argv, 'rc': p.returncode, 'version': p.stdout.strip(),
                          'executableSHA256': hashlib.sha256(Path(argv[0]).read_bytes()).hexdigest()}
        if p.returncode:
            raise RuntimeError(name + ' version check failed')
    (report / 'scanner-versions.json').write_text(json.dumps(versions, indent=2) + '\n')
    (report / 'scanner-rules.json').write_text(json.dumps({p.relative_to(tools / 'rules').as_posix():
        hashlib.sha256(p.read_bytes()).hexdigest() for p in (tools / 'rules').rglob('*') if p.is_file()}, indent=2) + '\n')
    gov = capture('govulncheck', [str(tools / 'govulncheck'), '-db', (tools / 'vulndb').as_uri(), '-json', './...'], module, report, env)
    gov_events = []
    decoder, text = json.JSONDecoder(), (report / 'govulncheck.stdout').read_text()
    while text.strip():
        event, end = decoder.raw_decode(text.lstrip())
        gov_events.append(event)
        text = text.lstrip()[end:]
    reachable = [e['finding'] for e in gov_events if 'finding' in e and
                 any(frame.get('function') for frame in e['finding'].get('trace', []))]
    gov.update(status='PASS' if gov['rc'] == 0 and not reachable and any('config' in e for e in gov_events) else
               'FINDINGS' if reachable else 'BLOCKED', findings=reachable,
               allFindings=[e['finding'] for e in gov_events if 'finding' in e])

    # Rules are local, pinned upstream security rules. No registry/auto fetch,
    # baseline diff, inline nosem suppression or source upload is used.
    raw = tools / 'semgrep.raw.json'
    with tempfile.TemporaryDirectory(prefix='smartdns-semgrep-', dir=tools) as temporary:
        scanroot = Path(temporary)
        for directory in ['smartdns', 'docs/smartdns']:
            shutil.copytree(root / directory, scanroot / directory)
        if (root / '.github/workflows/smartdns-ci.yml').exists():
            (scanroot / '.github/workflows').mkdir(parents=True)
            shutil.copy2(root / '.github/workflows/smartdns-ci.yml', scanroot / '.github/workflows/smartdns-ci.yml')
        shutil.copy2(module / 'build/ci/semgrepignore', scanroot / '.semgrepignore')
        sem = capture('semgrep', [str(tools / 'venv/bin/semgrep'), 'scan',
        *[arg for directory in ['go', 'python/lang/security', 'yaml/github-actions/security']
          for arg in ['--config', str(tools / 'rules' / directory)]],
        '--config', str(module / 'build/ci/config-rules.yml'),
        '--metrics=off', '--disable-version-check', '--disable-nosem', '--no-git-ignore', '--project-root', str(scanroot),
        '--scan-unknown-extensions', '--max-target-bytes=0', '--no-rewrite-rule-ids',
        '--error', '--strict', '--json', '--output', str(raw),
        'smartdns', 'docs/smartdns',
        *(['.github/workflows/smartdns-ci.yml'] if (root / '.github/workflows/smartdns-ci.yml').exists() else [])], scanroot, report, env)
    parsed = json.loads(raw.read_text()) if raw.exists() else {}
    # Only identifiers, locations, severity and message are retained. Source
    # snippets, metavariable values and propagated literals never reach artifact.
    findings = [{'rule': r['check_id'], 'path': r['path'], 'start': r['start'], 'end': r['end'],
                  'severity': r['extra']['severity']}
                for r in parsed.get('results', [])]
    errors = [{'type': e.get('type'), 'code': e.get('code'), 'level': e.get('level')}
              for e in parsed.get('errors', [])]
    clean = {'findings': findings, 'errors': errors, 'paths': parsed.get('paths', {}),
              'version': parsed.get('version')}
    (report / 'semgrep.json').write_text(json.dumps(clean, indent=2) + '\n')
    raw.unlink(missing_ok=True)
    approved = json.loads((module / 'build/ci/dispositions.json').read_text())['semgrep']
    for finding in findings:
        match = next((d for d in approved if d['path'] == finding['path'] and
                       d['line'] == finding['start']['line'] and d['endLine'] == finding['end']['line'] and
                       finding['rule'] == d['rule'] and
                      d['fileSHA256'] == hashlib.sha256((root / d['path']).read_bytes()).hexdigest()), None)
        finding['disposition'] = 'FALSE_POSITIVE' if match else 'OPEN'
        if match:
            finding['reason'] = match['reason']
    scanned = set(parsed.get('paths', {}).get('scanned', []))
    required_paths = {p.relative_to(root).as_posix() for directory in ['smartdns', 'docs/smartdns']
                      for p in (root / directory).rglob('*') if p.is_file()}
    if (root / '.github/workflows/smartdns-ci.yml').exists():
        required_paths.add('.github/workflows/smartdns-ci.yml')
    missing_paths = sorted(required_paths - scanned)
    sem.update(status='FINDINGS' if any(f['disposition'] == 'OPEN' for f in findings) else
               'PASS' if sem['rc'] in (0, 1) and not errors and not missing_paths else 'BLOCKED',
                findings=findings, errors=errors, missingPaths=missing_paths,
                requiredPaths=sorted(required_paths), scannedPaths=sorted(scanned))

    # Scan full source/config/docs, including historical evidence; no Git-history
    # scan of the unrelated parent VPN-AIO repository and no unredacted output.
    # Original values exist only in captured process memory to verify exact
    # reviewed digests. Never write raw stdout/stderr or scanner snippets.
    argv = [str(tools / 'gitleaks'), 'dir', '--no-banner', '--log-level', 'error',
            '--report-format', 'json', '--report-path', '/dev/stdout', str(root)]
    started = time.time()
    started_utc = datetime.now(timezone.utc).isoformat()
    process = subprocess.run(argv, cwd=root, env=env, capture_output=True, timeout=600)
    try:
        original_leaks = json.loads(process.stdout)
        if not valid_leak_report(original_leaks):
            original_leaks = None
    except (ValueError, UnicodeError):
        original_leaks = None
    leaks = classify_leaks(original_leaks or [], json.loads(
        (module / 'build/ci/leak-dispositions.json').read_text())['gitleaks'], root)
    (report / 'gitleaks.json').write_text(json.dumps(leaks, indent=2) + '\n')
    leak = {'name': 'gitleaks', 'argv': argv, 'rc': process.returncode, 'startedUTC': started_utc,
            'endedUTC': datetime.now(timezone.utc).isoformat(),
            'elapsedSeconds': round(time.time() - started, 3),
            'status': 'FINDINGS' if any(x['disposition'] == 'OPEN' for x in leaks) else
                      'PASS' if original_leaks is not None and (process.returncode == 0 or
                          (process.returncode == 1 and bool(leaks))) else 'BLOCKED',
            'findingCount': len(leaks), 'openFindings': sum(x['disposition'] == 'OPEN' for x in leaks)}
    result = {'scanners': [gov, sem, leak], 'status': 'PASS' if all(
        s['status'] == 'PASS' for s in [gov, sem, leak]) else 'FAIL'}
    (report / 'scanner-result.json').write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps({s['name']: s['status'] for s in [gov, sem, leak]}))
    return 0 if result['status'] == 'PASS' else 1


if __name__ == '__main__':
    sys.exit(main())
