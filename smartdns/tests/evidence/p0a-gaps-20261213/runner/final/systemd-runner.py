import hashlib
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import time

BASE = Path('/tmp/smartdns-p0a-gaps-20261213-2155')
PRIOR = Path('/tmp/smartdns-p0a-acceptance-20261212-1855')
TOOL = Path('/tmp/vpn-aio-v740-validation.X6T4PG')


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def write(path, value):
    with path.open('x') as f:
        json.dump(value,f,indent=2,sort_keys=True)
        f.write('\n')


def call(argv):
    p = subprocess.run(argv,stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True,timeout=15)
    return dict(argv=argv,rc=p.returncode,stdout=p.stdout,stderr=p.stderr)


def audit():
    processes = []
    needle = str(BASE).encode()
    for path in Path('/proc').glob('[0-9]*/cmdline'):
        try:
            data = path.read_bytes()
            if needle in data and int(path.parent.name) != os.getpid():
                processes.append(dict(pid=int(path.parent.name),argv=data.decode(errors='replace').split('\0')))
        except (OSError,ValueError):
            pass
    return dict(utc=time.strftime('%Y-%m-%dT%H:%M:%SZ',time.gmtime()),
                units=call(['systemctl','--user','list-units','--all','--no-legend','--plain','smartdns-p0a-*']),
                unitFiles=call(['systemctl','--user','list-unit-files','--no-legend','smartdns-p0a-*']),
                runtimeFiles=[str(p) for p in Path('/run/user/0/systemd').rglob('smartdns-p0a-*')],
                processes=processes)


def run(name, initial):
    resultdir = BASE/name
    resultdir.mkdir(mode=0o700)
    source = BASE/'systemd-compile-02/source'
    testbin = BASE/'bin/systemd-compile-02.test'
    for n in ('mnt','net'):
        assert os.readlink('/proc/self/ns/'+n) != initial[n]
    assert os.readlink('/proc/self/ns/pid') == initial['pid']
    for argv in (['mount','--make-rprivate','/'],
                 ['mount','--bind',str(source),str(source)],
                 ['mount','-o','remount,bind,ro',str(source)],
                 ['mount','--bind',str(PRIOR/'bin/host-final'),str(PRIOR/'bin/host-final')],
                 ['mount','-o','remount,bind,ro',str(PRIOR/'bin/host-final')],
                 ['ip','link','set','lo','up']):
        subprocess.run(argv,check=True,stdout=subprocess.DEVNULL)
    binaries = {'smartdnsctl':'3f5c003a835f49819d63bdc67b7f62193dc0fc1ad8c1ca4a08e4c3b00c02682b',
                'smartdnsd':'11fe8f0b01c1fcdaa7691ade1bb44589a389e78d37c90d14f979632f65016741'}
    assert all(sha(PRIOR/'bin/host-final'/n)==h for n,h in binaries.items())
    env = dict(PATH='/usr/sbin:/usr/bin:/bin',HOME='/root',XDG_RUNTIME_DIR='/run/user/0',
               DBUS_SESSION_BUS_ADDRESS='unix:path=/run/user/0/bus',LANG='C.UTF-8',TZ='UTC',
               SMARTDNS_SYSTEMD_TEST='1',SMARTDNS_SYSTEMD_CTL=str(PRIOR/'bin/host-final/smartdnsctl'),
                SMARTDNS_SYSTEMD_DAEMON=str(PRIOR/'bin/host-final/smartdnsd'),TMPDIR=str(BASE/'tmp'),
                SMARTDNS_SYSTEMD_TMPDIR=str(BASE/'tmp'))
    write(resultdir/'environment.json',env)
    write(resultdir/'isolation.json',dict(initial=initial,current={n:os.readlink('/proc/self/ns/'+n) for n in initial},
              sourceReadOnly=True,priorBinariesReadOnly=True,privateNetwork=True,sharedPIDNamespaceForSystemdObservation=True))
    argv = [str(testbin),'-test.v','-test.run=^TestSystemdTemporaryUserUnitHostLifecycle$','-test.count=1','-test.timeout=100s']
    log = resultdir/'systemd-native.log'
    before = audit()
    write(resultdir/'before.json',before)
    start = time.monotonic()
    with log.open('xb') as f:
        p = subprocess.Popen(argv,cwd=source/'tests/integration',env=env,stdout=f,stderr=subprocess.STDOUT,start_new_session=True)
        timeout = False
        try:
            rc = p.wait(timeout=110)
        except subprocess.TimeoutExpired:
            timeout = True
            os.killpg(p.pid,signal.SIGKILL)
            rc = p.wait()
    result = dict(argv=argv,cwd=str(source/'tests/integration'),returncode=rc,timedOut=timeout,
                  startedUTC=time.strftime('%Y-%m-%dT%H:%M:%SZ',time.gmtime(time.time()-(time.monotonic()-start))),
                  elapsedSeconds=time.monotonic()-start,logSHA256=sha(log),testBinarySHA256=sha(testbin),
                  daemonBinariesSHA256=binaries,after=audit())
    write(resultdir/'result.json',result)
    print(json.dumps(result),flush=True)
    raise SystemExit(rc)


if __name__ == '__main__':
    os.umask(0o077)
    mode,name = sys.argv[1:3]
    assert name.replace('-','').isalnum()
    if mode == 'launch':
        initial = {n:os.readlink('/proc/self/ns/'+n) for n in ('pid','mnt','net')}
        raise SystemExit(subprocess.run(['unshare','--mount','--net','--fork','python3','-B',__file__,'run',name,json.dumps(initial)],timeout=130).returncode)
    elif mode == 'run':
        run(name,json.loads(sys.argv[3]))
    elif mode == 'audit':
        print(json.dumps(audit(),indent=2))
    else:
        raise ValueError(mode)
