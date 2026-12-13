"""Native checks with structured results, positive SQLite proof and skip accounting."""
import hashlib
import json
import os
from pathlib import Path
import platform
import subprocess
import sys
import time
from datetime import datetime, timezone
from redaction import retain_output
import tempfile


def run(name, argv, cwd, report):
    started = time.time()
    started_utc = datetime.now(timezone.utc).isoformat()
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        try:
            p = subprocess.run(argv, cwd=cwd, stdout=out, stderr=err, timeout=600)
            code, timed_out = p.returncode, False
        except subprocess.TimeoutExpired:
            code, timed_out = 124, True
        out.seek(0); err.seek(0)
        retain_output(report / (name + '.stdout'), out.read(), 'go-test' if 'test' in argv else 'metadata')
        retain_output(report / (name + '.stderr'), err.read())
    return {'name': name, 'argv': argv, 'rc': code, 'timedOut': timed_out, 'startedUTC': started_utc,
            'endedUTC': datetime.now(timezone.utc).isoformat(),
             'elapsedSeconds': round(time.time() - started, 3)}


def test_results(path, expected_no_tests=()):
    events = [json.loads(line) for line in path.read_text().splitlines() if line.startswith('{')]
    passed = [{'package': e['Package'], 'test': e['Test']} for e in events
              if e.get('Test') and e['Action'] == 'pass']
    failed = [e for e in events if e['Action'] == 'fail']
    no_tests = [e['Package'] for e in events if e['Action'] == 'skip' and
                not e.get('Test') and e['Package'] in expected_no_tests]
    skipped = [{'package': e['Package'], 'test': e.get('Test')} for e in events if e['Action'] == 'skip'
               and (e.get('Test') or e['Package'] not in expected_no_tests)]
    return passed, failed, skipped, no_tests


def main():
    module, report, binary_dir = map(Path, sys.argv[1:4])
    root_fixture = len(sys.argv) > 4 and sys.argv[4] == 'root-fixture'
    report.mkdir(parents=True, exist_ok=True)
    binary_dir.mkdir(parents=True, exist_ok=True)
    env = json.loads(subprocess.check_output(['go', 'env', '-json', 'GOOS', 'GOHOSTOS', 'GOARCH',
        'GOHOSTARCH', 'CGO_ENABLED', 'GOWORK', 'GOVERSION', 'CC']))
    if not (env['GOOS'] == env['GOHOSTOS'] == 'linux' and
            env['GOARCH'] == env['GOHOSTARCH'] == 'amd64' and
            env['CGO_ENABLED'] == '1' and env['GOWORK'] == 'off'):
        raise RuntimeError('BLOCKED: matching Linux/amd64 CGO1 admission failed')
    environment = {'go': env, 'platform': platform.platform(),
                   'namespaces': {n: os.readlink('/proc/self/ns/' + n) for n in ['mnt', 'net', 'pid']},
                   'interfaces': json.loads(subprocess.check_output(['ip', '-j', 'address'])),
                   'network': 'private namespace; loopback only', 'moduleReadOnly': True,
                   'dependencyCacheReadOnly': True,
                   'compiler': subprocess.check_output([env['CC'], '--version'], text=True).splitlines()[0]}
    (report / 'native-environment.json').write_text(json.dumps(environment, indent=2) + '\n')
    if root_fixture:
        check = run('root-owner-test', ['go', 'test', '-mod=readonly', '-count=1', '-timeout=120s', '-json',
            './internal/lifecycle', '-run', '^TestArtifactFixtureRejectsUnsafePathsAndUnsupportedActions$/^foreign_owner$'], module, report)
        passed, failed, skipped, _ = test_results(report / 'root-owner-test.stdout')
        positive = any(p['test'].endswith('/foreign_owner') for p in passed)
        result = {'command': check, 'passedTests': passed, 'skippedTests': skipped,
                  'status': 'PASS' if check['rc'] == 0 and positive and not failed and not skipped else 'FAIL'}
        (report / 'root-owner-result.json').write_text(json.dumps(result, indent=2) + '\n')
        return 0 if result['status'] == 'PASS' else 1
    inventory = subprocess.check_output(['go', 'list', '-mod=readonly', '-f',
        '{{if and (not .TestGoFiles) (not .XTestGoFiles)}}{{.ImportPath}}{{end}}', './...'], cwd=module, text=True)
    expected_no_tests = set(inventory.split())
    commands = [run('tests', ['go', 'test', '-mod=readonly', '-count=1', '-timeout=300s', '-json', './...'], module, report)]
    passed, failed, skipped, no_tests = test_results(report / 'tests.stdout', expected_no_tests)
    # These two supplemental tests and the two non-CGO guards are explicitly
    # inapplicable here. Every other skip is a missing acceptance result.
    permitted = {'TestProcessManagerDeterministicPIDReuse', 'TestSystemdTemporaryUserUnitHostLifecycle',
                 'TestUnavailableSQLiteFailsClosed', 'TestNoNativeSQLiteNeverStartsListener',
                 'TestArtifactFixtureRejectsUnsafePathsAndUnsupportedActions/foreign_owner'}
    unexpected = [s for s in skipped if s['test'] not in permitted]
    sqlite_required = {'TestNativeInitialMigrationRollsBackAtomically',
                       'TestNativeCanceledTransactionDoesNotPublish',
                       'TestNativeCompetingHandlesCAS',
                       'TestNativeIndependentJournalPersistsActiveTargetFence',
                        'TestNativeSQLiteManagementRoundTrip'}
    lifecycle_required = {'TestBootstrapFencesQueuedAndRunningWithoutReplay',
                          'TestRecoveryWriteFailureRollsBackAndReleasesOwner',
                          'TestJournalLockReleasedAfterOwnerDeath',
                          'TestNativeClosedSnapshotRestoreStartsFenced',
                          'TestBrokerJournalIndependentOfControllerAndRestart',
                          'TestNativeProcessLifecycle', 'TestNativeProcessOwnerCrash',
                          'TestNativeArtifactProcessRoundTrip', 'TestNativeArtifactStartGuards',
                          'TestHostCLINativeLifecycle', 'TestHostCLIOwnerSignalsAndCancellation',
                          'TestHostCLIClientCancellationDuringStop'}
    executed = {p['test'] for p in passed}
    sqlite_ok = sqlite_required <= executed
    lifecycle_missing = sorted(lifecycle_required - executed)
    commands.append(run('vet', ['go', 'vet', '-mod=readonly', './...'], module, report))
    commands.append(run('build', ['go', 'build', '-mod=readonly', '-buildvcs=false', '-o',
                                str(binary_dir) + '/', './cmd/smartdnsd', './cmd/smartdnsctl'], module, report))
    binaries = {}
    if commands[-1]['rc'] == 0:
        for name in ['smartdnsd', 'smartdnsctl']:
            path = binary_dir / name
            binaries[name] = {'size': path.stat().st_size,
                              'sha256': hashlib.sha256(path.read_bytes()).hexdigest(),
                              'buildInfo': subprocess.check_output(['go', 'version', '-m', str(path)], text=True)}
    result = {'commands': commands, 'passedTests': passed, 'failedTests': failed,
              'skippedTests': skipped, 'unexpectedSkips': unexpected, 'packagesWithoutTests': no_tests,
              'SQLiteCGO': 'PASS' if sqlite_ok else 'FAIL', 'binaries': binaries,
              'missingLifecycleTests': lifecycle_missing,
              'supplemental': {'preWaitPID': 'NOT RUN', 'systemd': 'NOT RUN', 'postWaitPID': 'NOT RUN'},
              'status': 'PASS' if passed and not failed and not unexpected and sqlite_ok and not lifecycle_missing and
                        all(c['rc'] == 0 for c in commands) else 'FAIL'}
    (report / 'native-result.json').write_text(json.dumps(result, indent=2) + '\n')
    print(json.dumps({k: result[k] for k in ['status', 'SQLiteCGO', 'skippedTests', 'unexpectedSkips']}))
    return 0 if result['status'] == 'PASS' else 1


if __name__ == '__main__':
    sys.exit(main())
