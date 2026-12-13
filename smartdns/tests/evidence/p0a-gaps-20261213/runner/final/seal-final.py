"""Generate a distinct final manifest and verify every delivered byte and Git guard."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
from datetime import datetime, timezone


ROOT = Path(r'C:\Users\mef\.local\share\opencode\worktree\e0bdca\smartdns-unified-design-20261212')
BASE = Path(r'C:\Users\mef\AppData\Local\Temp\opencode\smartdns-p0a-gaps-20261213')
DEST = ROOT / 'smartdns/tests/evidence/p0a-gaps-20261213'
MANIFEST = ROOT / 'smartdns/SHA256SUMS.final'
ENV = dict(os.environ, GIT_OPTIONAL_LOCKS='0')


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def git(*args):
    return subprocess.check_output(['git', *args], cwd=ROOT, env=ENV).decode('utf-8').strip()


def save(path, value):
    with path.open('x', encoding='utf-8', newline='\n') as f:
        json.dump(value, f, ensure_ascii=False, indent=2)
        f.write('\n')


def files():
    return sorted(p for folder in ('smartdns', 'docs/smartdns') for p in (ROOT / folder).rglob('*')
                  if p.is_file() and p != MANIFEST)


baseline = json.loads((BASE / 'baseline.json').read_text())
acceptance = json.loads((DEST / 'acceptance-final.json').read_text())
assert acceptance['overallP0A'] == 'PARTIAL'
assert acceptance['systemd']['status'] == 'PASS_BOUNDED'
assert len(acceptance['systemd']['receipts']) == 2
assert acceptance['preWaitPIDRace']['status'] == 'NOT RUN'
assert acceptance['reviews']['quality']['resolution'] == 'RESOLVED'
assert acceptance['reviews']['security']['verdict'] == 'CLEAR_STATIC'
expected_new = acceptance['newSourceHashes']
assert all(sha(ROOT / n) == value for n, value in expected_new.items())


def git_guard():
    assert git('branch', '--show-current') == baseline['branch']
    assert git('rev-parse', 'HEAD') == baseline['head']
    assert sha(Path(baseline['indexPath'])) == baseline['indexSHA256']
    assert git('show-ref') == baseline['refs']
    assert not git('diff', '--cached', '--name-status')
    assert not git('diff', '--name-status')
    entries = git('ls-files', '--stage', '-z').split('\0')
    regular = [e for e in entries if e.startswith('100')]
    links = [e for e in entries if e.startswith('160000')]
    assert len(regular) == 998 and len(links) == 2
    for name, value in baseline['protectedTrackedSHA256'].items():
        assert sha(ROOT / name) == value, name
    status = git('status', '--porcelain=v1', '--untracked-files=all')
    assert all(line.startswith('?? ') and line[3:].startswith(('smartdns/', 'docs/smartdns/'))
               for line in status.splitlines())
    assert sha(ROOT / 'smartdns/SHA256SUMS') == baseline['manifestSHA256']
    return dict(branch=baseline['branch'], head=baseline['head'],
                indexPath=baseline['indexPath'], indexSHA256=baseline['indexSHA256'],
                indexUnchanged=True, refsUnchanged=True,
                staged=0, trackedChanges=0, protectedTrackedMatched=998,
                gitlinks=links, rootProgressSHA256=sha(ROOT / 'PROGRESS.md'),
                rootHandoffSHA256=sha(ROOT / 'HANDOFF.md'),
                statusEntries=len(status.splitlines()), status=status)


state = git_guard()
matched = []
changed = {}
for name, value in baseline['startingFilesSHA256'].items():
    current = sha(ROOT / name)
    if current == value:
        matched.append(name)
    else:
        assert name == 'smartdns/README.md', name
        changed[name] = dict(beforeSHA256=value, finalSHA256=current)
assert sum('/tests/evidence/' in n for n in matched) == 232
assert sum(n.endswith('.go') and not n.endswith('_test.go') for n in matched) == 41
assert set(changed) == {'smartdns/README.md'}
for p in DEST.rglob('*.json'):
    json.loads(p.read_text(encoding='utf-8'))
readme = ROOT / 'smartdns/README.md'
body = readme.read_bytes()
assert b'\r' not in body and body.endswith(b'\n')
text = body.decode('utf-8')
assert not any(line.rstrip() != line for line in text.splitlines())
final_part = text.split('Independent Go module for Controller, Relay and Exit **management only**.', 1)[0]
for target in re.findall(r'\]\(([^)]+)\)', final_part):
    if not target.startswith(('https:', 'http:', '#')):
        target_path = readme.parent / target
        assert target_path.is_file() or target_path == MANIFEST or target_path == DEST / 'scope-final.json', target
assert 'Final bounded delivery; overall P0-A remains PARTIAL.' in final_part
assert 'pre-Wait PID race remains **NOT RUN**' in final_part
assert 'success/exited/0' in (DEST / 'reviews-final.json').read_text()

copy_path = DEST / 'runner/final/seal-final.py'
assert not copy_path.exists()
with copy_path.open('xb') as f:
    f.write(Path(__file__).read_bytes())
new = {p.relative_to(ROOT).as_posix(): sha(p) for p in files()
       if p.relative_to(ROOT).as_posix() not in baseline['startingFilesSHA256']}
assert all(n.startswith('smartdns/tests/evidence/p0a-gaps-20261213/') or n in expected_new
           for n in new)
scope = dict(utc=datetime.now(timezone.utc).isoformat(), **state,
             startingManifestSHA256=baseline['manifestSHA256'], startingManifestRetained=True,
             startingFileHashesMatched=len(matched), previousEvidenceFilesMatched=232,
             productionGoFilesMatched=41, changedExistingFiles=changed,
             newFilesSHA256=new, newTestHashes=expected_new,
             newFilesHashExclusions=['smartdns/tests/evidence/p0a-gaps-20261213/scope-final.json',
                                    'smartdns/SHA256SUMS.final'],
             finalManifest='smartdns/SHA256SUMS.final',
             finalManifestCoverage='All current smartdns and docs/smartdns files, including this scope; only final manifest itself excluded',
             forbiddenRootDocumentsWritten=False, alternateContinuityFileCreated=False,
             workflowWrites=False, productionActions=False, p0bStarted=False,
             productTestRunsThisClosure=0, systemdThirdRun=False, pidTestRepeated=False,
             QA='Parent verified original execution metadata/stdout/stderr/input hashes, compile source, remote retained binary/log pins, two positive runtime receipt records and independent readback; no product test/build rerun',
             duplicateProductChecks='NOT RUN: unchanged inputs, no practical value and explicit user prohibition on repeats',
             implementationStatus='No production or test source modified in this closure; existing report/evidence/final manifest only',
             verificationStatus='PASS for bounded recovered systemd receipts/cleanup and source/Git checks; overall P0-A PARTIAL')
save(DEST / 'scope-final.json', scope)
all_files = files()
content = ''.join(f'{sha(p)}  {p.relative_to(ROOT).as_posix()}\n' for p in all_files)
assert not MANIFEST.exists()
with MANIFEST.open('x', encoding='utf-8', newline='\n') as f:
    f.write(content)
verified = {}
for line in MANIFEST.read_text(encoding='utf-8').splitlines():
    value, name = line.split('  ', 1)
    assert re.fullmatch('[0-9a-f]{64}', value) and name not in verified
    assert not Path(name).is_absolute() and '..' not in Path(name).parts
    assert sha(ROOT / name) == value, name
    verified[name] = value
assert set(verified) == {p.relative_to(ROOT).as_posix() for p in files()}
assert len(verified) == len(all_files)
final_state = git_guard()
assert all(sha(ROOT / n) == value for n, value in expected_new.items())
result = dict(utc=datetime.now(timezone.utc).isoformat(), status='PASS_FOR_PARTIAL_DELIVERY',
              overallP0A='PARTIAL', manifest='smartdns/SHA256SUMS.final',
              manifestSHA256=sha(MANIFEST), entries=len(verified),
              allEntriesReopenedAndMatched=True, exactFileSetMatched=True,
              startingManifestSHA256=sha(ROOT / 'smartdns/SHA256SUMS'),
              startingManifestPreserved=True, newTestHashes=expected_new,
              readmeSHA256=sha(readme), scopeSHA256=sha(DEST / 'scope-final.json'),
              acceptanceSHA256=sha(DEST / 'acceptance-final.json'),
              protectedTrackedMatched=998, indexUnchanged=True, refsUnchanged=True,
              staged=0, trackedChanges=0, branch=final_state['branch'], head=final_state['head'],
              statusEntries=final_state['statusEntries'],
              rootProgressSHA256=final_state['rootProgressSHA256'],
              rootHandoffSHA256=final_state['rootHandoffSHA256'],
              nativeWindows='BLOCKED / NOT RUN', nativeLinuxARM64='BLOCKED / NOT RUN',
              independentCI='BLOCKED / NOT RUN', scanners='BLOCKED / NOT PERFORMED',
              pidPostWait='PASS_BOUNDED_RETAINED', pidPreWait='NOT RUN: design only',
              systemd='PASS_BOUNDED: recovered run02, two positive owner receipts',
              cleanup='PASS_BOUNDED: independent read-only observer',
              thirdSystemdRun=False, testsRepeated=False,
              rootDocumentsWritten=False, workflowWritten=False, p0bStarted=False,
              publicationPerformed=False,
              verifierSHA256=sha(Path(__file__)))
save(BASE / 'closure-final-verification.json', result)
print(json.dumps(result, indent=2))
