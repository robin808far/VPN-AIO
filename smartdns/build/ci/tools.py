"""Temporary, pinned scanner provisioning; no system/global installation."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import urllib.request
import urllib.parse
from redaction import retain_output


def fetch(url, path, expected):
    parsed = urllib.parse.urlsplit(url)
    if parsed.scheme != 'https' or parsed.hostname not in {
            'files.pythonhosted.org', 'github.com', 'codeload.github.com'} or parsed.username or parsed.password:
        raise ValueError('unapproved pinned tool origin')
    with urllib.request.urlopen(url, timeout=120) as response, path.open('wb') as output:
        shutil.copyfileobj(response, output)
    actual = hashlib.sha256(path.read_bytes()).hexdigest()
    if actual != expected:
        raise RuntimeError('BLOCKED: download SHA256 mismatch: ' + path.name)
    return {'url': url, 'sha256': actual}


def main():
    tools, report = map(lambda p: Path(p).resolve(), sys.argv[1:])
    tools.mkdir(parents=True, exist_ok=True)
    report.mkdir(parents=True, exist_ok=True)
    os.umask(0o077)
    pins = json.loads((Path(__file__).parent / 'tool-pins.json').read_text())
    provenance = {'pins': pins, 'downloads': [], 'commands': []}

    def run(argv, env=None):
        p = subprocess.run(argv, env=env, capture_output=True, text=True, timeout=600)
        provenance['commands'].append({'argv': argv, 'rc': p.returncode})
        if p.returncode:
            # Keep dependency errors, never environment dumps or a source scan.
            retain_output(report / 'tool-install-error.txt', p.stderr.encode())
            raise RuntimeError('BLOCKED: temporary scanner provisioning failed')
        return p.stdout

    wheel = tools / 'pip.whl'
    provenance['downloads'].append(fetch(pins['pip']['url'], wheel, pins['pip']['sha256']))
    venv = tools / 'venv'
    run([sys.executable, '-m', 'venv', '--without-pip', str(venv)])
    env = dict(os.environ, PYTHONPATH=str(wheel), PIP_DISABLE_PIP_VERSION_CHECK='1', PIP_NO_INPUT='1')
    run([str(venv / 'bin/python'), '-m', 'pip', 'install', '--no-cache-dir', '--require-hashes',
         '--only-binary=:all:', '--report', str(report / 'semgrep-install.json'), '-r',
         str(Path(__file__).parent / 'semgrep-requirements.txt')], env)
    archive = tools / 'gitleaks.tar.gz'
    provenance['downloads'].append(fetch(pins['gitleaks']['url'], archive, pins['gitleaks']['sha256']))
    with tarfile.open(archive) as bundle:
        member = bundle.getmember('gitleaks')
        if not member.isfile():
            raise RuntimeError('invalid gitleaks archive')
        (tools / 'gitleaks').write_bytes(bundle.extractfile(member).read())
        (tools / 'gitleaks').chmod(0o700)
    rules = tools / 'rules.tar.gz'
    provenance['downloads'].append(fetch(pins['semgrepRules']['url'], rules, pins['semgrepRules']['sha256']))
    with tarfile.open(rules) as bundle:
        prefix = pins['semgrepRules']['prefix']
        rule_roots = ('/go/', '/python/lang/security/', '/yaml/github-actions/security/')
        members = [m for m in bundle.getmembers() if m.isfile() and any(m.name.startswith(prefix + p) for p in rule_roots)
                   and m.name.endswith(('.yaml', '.yml'))]
        if not members:
            raise RuntimeError('empty pinned Semgrep Go rules')
        for member in members:
            relative = Path(member.name).relative_to(prefix)
            if '..' in relative.parts:
                raise RuntimeError('unsafe rules archive entry')
            target = tools / 'rules' / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(bundle.extractfile(member).read())
    goenv = dict(os.environ, GOBIN=str(tools), GOPATH=str(tools / 'gopath'),
                 GOMODCACHE=str(tools / 'modcache'), GOCACHE=str(tools / 'gocache'),
                 GOWORK='off', GOTOOLCHAIN='local', CGO_ENABLED='0', GOSUMDB='sum.golang.org',
                 GOPROXY='https://proxy.golang.org', GOTELEMETRY='off')
    run(['go', 'install', 'golang.org/x/vuln/cmd/govulncheck@' + pins['govulncheck']['version']], goenv)
    provenance['govulncheckBuildInfo'] = run(['go', 'version', '-m', str(tools / 'govulncheck')])
    provenance['binarySHA256'] = {n: hashlib.sha256((tools / n).read_bytes()).hexdigest()
                                 for n in ['gitleaks', 'govulncheck']}
    provenance['semgrepSHA256'] = {p.relative_to(venv).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
        for p in venv.rglob('*') if p.is_file() and p.name in {'semgrep', 'semgrep-core', 'semgrep-core-proprietary'}}
    provenance['rulesSHA256'] = {p.relative_to(tools / 'rules').as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
        for p in (tools / 'rules').rglob('*') if p.is_file()}
    (report / 'tool-provenance.json').write_text(json.dumps(provenance, indent=2) + '\n')


if __name__ == '__main__':
    main()
