import hashlib
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import subprocess
import sys
import tarfile
import time

BASE = Path('/tmp/smartdns-p0a-acceptance-20261212-1855')
TOOL = Path('/tmp/vpn-aio-v740-validation.X6T4PG')


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def save(path, value):
    with path.open('x') as f:
        json.dump(value, f, indent=2, sort_keys=True)
        f.write('\n')


def hashes(root):
    return {p.relative_to(root).as_posix(): digest(p) for p in sorted(root.rglob('*')) if p.is_file()}


def extract(round_dir):
    request = json.loads((round_dir / 'input.json').read_text())
    archive = round_dir / 'source.tar.gz'
    if digest(archive) != request['archiveSHA256']:
        raise RuntimeError('source archive mismatch')
    source = round_dir / 'source'
    source.mkdir(mode=0o700)
    with tarfile.open(archive) as bundle:
        members = bundle.getmembers()
        if len(members) > 200 or sum(m.size for m in members) > 4 * 1024 * 1024:
            raise RuntimeError('source bound exceeded')
        if {m.name for m in members} != request['sourceSHA256'].keys():
            raise RuntimeError('source member mismatch')
        for m in members:
            p = Path(m.name)
            if not m.isfile() or p.is_absolute() or '..' in p.parts:
                raise RuntimeError('unsafe source member')
        bundle.extractall(source, filter='data')
    if hashes(source) != request['sourceSHA256']:
        raise RuntimeError('extracted source mismatch')


def limits():
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    resource.setrlimit(resource.RLIMIT_NOFILE, (1024, 1024))
    resource.setrlimit(resource.RLIMIT_CPU, (600, 600))


def main():
    os.umask(0o077)
    mode, name = sys.argv[1:3]
    round_dir = BASE / name
    if mode == 'prepare':
        extract(round_dir)
        cache = BASE / 'modcache'
        if not cache.exists():
            cache.mkdir(mode=0o700)
            relative = Path('github.com/mattn/go-sqlite3@v1.14.42')
            original = TOOL / 'modcache' / relative
            original_hashes = hashes(original)
            if not original_hashes or any(p.is_symlink() for p in original.rglob('*')):
                raise RuntimeError('unsafe dependency cache')
            shutil.copytree(original, cache / relative)
            if hashes(cache / relative) != original_hashes:
                raise RuntimeError('dependency copy mismatch')
            metadata = Path('cache/download/github.com/mattn/go-sqlite3/@v')
            (cache / metadata).mkdir(parents=True)
            for suffix in ('.mod', '.info', '.ziphash', '.zip'):
                src = TOOL / 'modcache' / metadata / ('v1.14.42' + suffix)
                if src.is_file():
                    shutil.copyfile(src, cache / metadata / src.name)
            save(BASE / 'dependency-copy.json', dict(source=str(original), hashes=original_hashes))
        for directory in ('gocache', 'gopath', 'tmp', 'gotmp', 'bin'):
            (BASE / directory).mkdir(mode=0o700, exist_ok=True)
        print('PREPARED', name, flush=True)
        return
    if mode == 'isolate':
        for argv in (['mount', '--make-rprivate', '/'],
                     ['mount', '--bind', str(TOOL), str(TOOL)],
                     ['mount', '-o', 'remount,bind,ro', str(TOOL)],
                     ['mount', '--bind', str(round_dir / 'source'), str(round_dir / 'source')],
                     ['mount', '-o', 'remount,bind,ro', str(round_dir / 'source')],
                     ['mount', '--bind', str(BASE / 'modcache'), str(BASE / 'modcache')],
                     ['mount', '-o', 'remount,bind,ro', str(BASE / 'modcache')],
                     ['ip', 'link', 'set', 'lo', 'up']):
            subprocess.run(argv, check=True, stdout=subprocess.DEVNULL)
    else:
        raise RuntimeError('invalid runner mode')
    source = round_dir / 'source'
    request = json.loads((round_dir / 'input.json').read_text())
    env = dict(GOROOT=str(TOOL / 'goroot/go'),
               PATH=f'{TOOL}/goroot/go/bin:{TOOL}/bin:{TOOL}/toolchain/usr/bin:/usr/sbin:/usr/bin:/bin',
               CGO_ENABLED='1', GOOS='linux', GOARCH='amd64', GOTOOLCHAIN='local',
               GOPROXY='off', GOSUMDB='off', GOVCS='*:off', GOMAXPROCS='2', GOENV='off', GOWORK='off', GOFLAGS='',
               GOMODCACHE=str(BASE / 'modcache'), GOCACHE=str(BASE / 'gocache'), GOPATH=str(BASE / 'gopath'),
               TMPDIR=str(BASE / 'tmp'), GOTMPDIR=str(BASE / 'gotmp'),
               CC=str(TOOL / 'toolchain/usr/bin/x86_64-linux-gnu-gcc-13'),
               LD_LIBRARY_PATH=str(TOOL / 'toolchain/usr/lib/x86_64-linux-gnu'),
               LANG='C.UTF-8', LC_ALL='C.UTF-8', TZ='UTC')
    save(round_dir / 'environment.json', env)
    save(round_dir / 'isolation.json', dict(pid=os.getpid(), namespaces={n: os.readlink('/proc/self/ns/' + n) for n in ('mnt','net','pid')},
                                          interfaces=json.loads(subprocess.check_output(['ip', '-j', 'addr'])),
                                          toolsReadOnly=True, sourceReadOnly=True, dependenciesReadOnly=True))
    go = str(TOOL / 'goroot/go/bin/go')
    results = []
    for command in request['commands']:
        argv = [go, *command['args']]
        name = command['name']
        log = round_dir / (name + '.log')
        started = time.monotonic()
        before = hashes(source)
        with log.open('xb') as output:
            process = subprocess.Popen(argv, cwd=source, env=env, stdout=output, stderr=subprocess.STDOUT,
                                       start_new_session=True, preexec_fn=limits)
            timed_out = False
            try:
                rc = process.wait(timeout=command.get('timeout', 300))
            except subprocess.TimeoutExpired:
                timed_out = True
                os.killpg(process.pid, signal.SIGKILL)
                rc = process.wait()
        after = hashes(source)
        verdicts = {}
        for line in log.read_text(errors='replace').splitlines():
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if event.get('Test') and event.get('Action') in ('pass', 'fail', 'skip'):
                verdicts[event.get('Package', '') + '/' + event['Test']] = event['Action']
        result = dict(name=name, argv=argv, environment=env, cwd=str(source),
                      startedUTC=time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime(time.time() - (time.monotonic()-started))),
                      elapsedSeconds=time.monotonic()-started, returncode=rc, timedOut=timed_out,
                      logSHA256=digest(log), sourceMatchesInput=before == after == request['sourceSHA256'], tests=verdicts)
        save(round_dir / (name + '.result.json'), result)
        results.append(result)
        print(json.dumps({k: result[k] for k in ('name','returncode','elapsedSeconds','sourceMatchesInput')}) , flush=True)
        if rc != command.get('expectedRC', 0) or timed_out or not result['sourceMatchesInput']:
            break
    save(round_dir / 'result.json', dict(commands=results, expected=len(request['commands']), sourceSHA256=hashes(source)))
    raise SystemExit(0 if len(results) == len(request['commands']) and all(r['returncode'] == c.get('expectedRC',0) and r['sourceMatchesInput'] for r,c in zip(results,request['commands'])) else 1)


if __name__ == '__main__':
    main()
