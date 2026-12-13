import hashlib
import json
import os
from pathlib import Path
import resource
import signal
import subprocess
import sys
import tarfile
import time

BASE = Path('/tmp/smartdns-p0a-gaps-20261213-2155')
TOOL = Path('/tmp/vpn-aio-v740-validation.X6T4PG')
PRIOR = Path('/tmp/smartdns-p0a-acceptance-20261212-1855')


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def save(path, value):
    with path.open('x') as f:
        json.dump(value, f, indent=2, sort_keys=True)
        f.write('\n')


def hashes(root):
    return {p.relative_to(root).as_posix(): digest(p) for p in sorted(root.rglob('*')) if p.is_file()}


def prepare(name):
    round_dir = BASE / name
    request = json.loads((round_dir / 'input.json').read_text())
    archive = round_dir / 'source.tar.gz'
    assert digest(archive) == request['archiveSHA256']
    source = round_dir / 'source'
    source.mkdir(mode=0o700)
    with tarfile.open(archive) as bundle:
        members = bundle.getmembers()
        assert len(members) < 200 and sum(m.size for m in members) < 4 * 1024 * 1024
        assert {m.name for m in members} == request['sourceSHA256'].keys()
        for member in members:
            assert member.isfile() and not Path(member.name).is_absolute() and '..' not in Path(member.name).parts
        bundle.extractall(source, filter='data')
    assert hashes(source) == request['sourceSHA256']
    for directory in ('gocache', 'gopath', 'tmp', 'gotmp', 'bin'):
        (BASE / directory).mkdir(mode=0o700, exist_ok=True)
    print('PREPARED', name, flush=True)


def run(name, initial):
    assert os.getpid() == 1
    assert all(os.readlink('/proc/self/ns/' + n) != initial[n] for n in initial)
    round_dir = BASE / name
    source = round_dir / 'source'
    for argv in (['mount', '--make-rprivate', '/'],
                 ['mount', '--bind', str(TOOL), str(TOOL)],
                 ['mount', '-o', 'remount,bind,ro', str(TOOL)],
                 ['mount', '--bind', str(source), str(source)],
                 ['mount', '-o', 'remount,bind,ro', str(source)],
                 ['mount', '--bind', str(PRIOR/'modcache'), str(PRIOR/'modcache')],
                 ['mount', '-o', 'remount,bind,ro', str(PRIOR/'modcache')],
                 ['ip', 'link', 'set', 'lo', 'up']):
        subprocess.run(argv, check=True, stdout=subprocess.DEVNULL)
    env = dict(GOROOT=str(TOOL/'goroot/go'), PATH=f'{TOOL}/goroot/go/bin:{TOOL}/bin:{TOOL}/toolchain/usr/bin:/usr/sbin:/usr/bin:/bin',
               CGO_ENABLED='1', GOOS='linux', GOARCH='amd64', GOTOOLCHAIN='local', GOPROXY='off',
               GOSUMDB='off', GOVCS='*:off', GOMAXPROCS='2', GOENV='off', GOWORK='off', GOFLAGS='',
               GOMODCACHE=str(PRIOR/'modcache'), GOCACHE=str(PRIOR/'gocache'), GOPATH=str(BASE/'gopath'),
               TMPDIR=str(BASE/'tmp'), GOTMPDIR=str(BASE/'gotmp'),
               CC=str(TOOL/'toolchain/usr/bin/x86_64-linux-gnu-gcc-13'),
               LD_LIBRARY_PATH=str(TOOL/'toolchain/usr/lib/x86_64-linux-gnu'), LANG='C.UTF-8', LC_ALL='C.UTF-8', TZ='UTC',
               SMARTDNS_PID_REUSE_TEST='1', SMARTDNS_INITIAL_PID_NS=initial['pid'])
    save(round_dir/'environment.json', env)
    save(round_dir/'isolation.json', dict(pid=os.getpid(), namespaces={n: os.readlink('/proc/self/ns/'+n) for n in initial},
        initial=initial, interfaces=json.loads(subprocess.check_output(['ip','-j','addr'])), toolsReadOnly=True,
        sourceReadOnly=True, dependenciesReadOnly=True))
    request = json.loads((round_dir/'input.json').read_text())
    results = []
    for command in request['commands']:
        argv = [str(TOOL/'goroot/go/bin/go'), *command['args']]
        log = round_dir/(command['name']+'.log')
        start = time.monotonic()
        before = hashes(source)
        with log.open('xb') as f:
            def limits():
                resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
                resource.setrlimit(resource.RLIMIT_NOFILE, (1024, 1024))
                resource.setrlimit(resource.RLIMIT_CPU, (180, 180))
            process = subprocess.Popen(argv, cwd=source, env=env, stdout=f, stderr=subprocess.STDOUT,
                                       start_new_session=True, preexec_fn=limits)
            timedout = False
            try:
                rc = process.wait(timeout=command.get('timeout', 90))
            except subprocess.TimeoutExpired:
                timedout = True
                os.killpg(process.pid, signal.SIGKILL)
                rc = process.wait()
        tests = {}
        for line in log.read_text(errors='replace').splitlines():
            try:
                event = json.loads(line)
            except ValueError:
                continue
            if event.get('Test') and event.get('Action') in ('pass','fail','skip'):
                tests[event['Test']] = event['Action']
        result = dict(name=command['name'], argv=argv, cwd=str(source), startedUTC=time.strftime('%Y-%m-%dT%H:%M:%SZ',time.gmtime(time.time()-(time.monotonic()-start))),
                      elapsedSeconds=time.monotonic()-start, returncode=rc, timedOut=timedout, logSHA256=digest(log),
                      sourceMatchesInput=before == hashes(source) == request['sourceSHA256'], tests=tests)
        save(round_dir/(command['name']+'.result.json'), result)
        results.append(result)
        print(json.dumps(result), flush=True)
        if rc or timedout or not result['sourceMatchesInput']:
            break
    save(round_dir/'result.json', dict(commands=results, expected=len(request['commands']), sourceSHA256=hashes(source)))
    raise SystemExit(0 if len(results)==len(request['commands']) and all(r['returncode']==0 and r['sourceMatchesInput'] for r in results) else 1)


if __name__ == '__main__':
    os.umask(0o077)
    mode, name = sys.argv[1:3]
    assert name.replace('-', '').isalnum()
    if mode == 'prepare':
        prepare(name)
    elif mode == 'launch':
        initial = {n: os.readlink('/proc/self/ns/'+n) for n in ('pid','mnt','net')}
        argv = ['unshare','--mount','--net','--pid','--fork','--kill-child','--mount-proc',
                'python3','-B',__file__,'run',name,json.dumps(initial)]
        raise SystemExit(subprocess.run(argv, timeout=200).returncode)
    elif mode == 'run':
        run(name, json.loads(sys.argv[3]))
    else:
        raise ValueError(mode)
