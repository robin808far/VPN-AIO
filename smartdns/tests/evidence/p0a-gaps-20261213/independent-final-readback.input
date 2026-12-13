"""Read-only final observation of the existing SmartDNS fixture; never starts it."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time


BASE = Path('/tmp/smartdns-p0a-gaps-20261213-2155')
PRIOR = Path('/tmp/smartdns-p0a-acceptance-20261212-1855')
TOOL = Path('/tmp/vpn-aio-v740-validation.X6T4PG/goroot/go')
UNIT = 'smartdns-p0a-9954cbfc-6602-41fb-af15-aaf66347bb8a.service'
FIXTURE = BASE / 'tmp/h-2957746919'
ENV = dict(PATH='/usr/sbin:/usr/bin:/bin', HOME='/root', LANG='C', LC_ALL='C',
           XDG_RUNTIME_DIR='/run/user/0', DBUS_SESSION_BUS_ADDRESS='unix:path=/run/user/0/bus',
           SYSTEMD_PAGER='cat', SYSTEMD_COLORS='0')


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def call(argv):
    p = subprocess.run(argv, env=ENV, capture_output=True, text=True, timeout=15)
    return dict(argv=argv, rc=p.returncode, stdout=p.stdout, stderr=p.stderr)


def process_record(path):
    try:
        body = (path / 'cmdline').read_bytes()
        exe = os.readlink(path / 'exe')
    except FileNotFoundError:
        return None
    return dict(pid=int(path.name), argv=body.decode(errors='replace').split('\0'),
                executable=exe, net=os.readlink(path / 'ns/net'))


result = dict(utc=time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime()),
              action='independent read-only recovery/readback; no launch/stop/kill/unlink',
              exactUnit=UNIT, exactFixture=str(FIXTURE), fixtureAbsent=not os.path.lexists(FIXTURE))
result['units'] = call(['systemctl', '--user', 'list-units', '--all', '--no-legend', '--plain', 'smartdns-p0a-*'])
result['unitFiles'] = call(['systemctl', '--user', 'list-unit-files', '--no-legend', 'smartdns-p0a-*'])
result['exactUnitShow'] = call(['systemctl', '--user', 'show', UNIT, '-p', 'LoadState', '-p', 'ActiveState', '-p', 'MainPID'])
result['runtimeFiles'] = [str(p) for p in Path('/run/user/0/systemd').rglob('smartdns-p0a-*')]
result['temporaryDirectoryEntries'] = [str(p) for p in sorted((BASE / 'tmp').iterdir())]
result['retainedResultSHA256'] = {str(p.relative_to(BASE)): sha(p) for p in (
    BASE / 'systemd-native-02/result.json', BASE / 'systemd-native-02/systemd-native.log',
    BASE / 'systemd-compile-02/source/tests/integration/systemd_user_linux_cgo_test.go',
    BASE / 'bin/systemd-compile-02.test')}
result['retainedBinarySHA256'] = {name: sha(PRIOR / 'bin/host-final' / name) for name in ('smartdnsctl', 'smartdnsd')}
observed = []
namespaces = {}
errors = []
for path in Path('/proc').glob('[0-9]*'):
    if int(path.name) == os.getpid():
        continue
    try:
        record = process_record(path)
        if record is None:
            continue
        namespaces.setdefault(record['net'], path)
        text = '\0'.join(record['argv'])
        if str(BASE) in text or str(FIXTURE) in text or 'smartdns-p0a-' in text or record['executable'] in (
                str(PRIOR / 'bin/host-final/smartdnsctl'), str(PRIOR / 'bin/host-final/smartdnsd')):
            observed.append(record)
    except FileNotFoundError:
        continue
    except OSError as exc:
        errors.append(dict(path=str(path), error=str(exc)))
result['matchingProcesses'] = observed
result['observationErrors'] = errors
old = []
for pid, start in ((251385, '79363879'), (251410, '79363978'), (251441, '79364047')):
    path = Path('/proc') / str(pid) / 'stat'
    try:
        fields = path.read_text().rsplit(')', 1)[1].split()
        old.append(dict(pid=pid, expectedStart=start, currentStart=fields[19],
                        sameGeneration=fields[19] == start, state=fields[0]))
    except FileNotFoundError:
        old.append(dict(pid=pid, expectedStart=start, absent=True, sameGeneration=False))
result['oldProcessGenerations'] = old
result['hostListeners'] = call(['ss', '-H', '-lntup'])
result['unixListeners'] = call(['ss', '-H', '-lxnp'])
result['networkNamespaces'] = {}
for ns, path in namespaces.items():
    try:
        listening = {}
        for name in ('tcp', 'tcp6', 'udp', 'udp6', 'unix'):
            rows = (path / 'net' / name).read_text().splitlines()[1:]
            if name.startswith('tcp'):
                rows = [row for row in rows if row.split()[3] == '0A']
            listening[name] = rows
        result['networkNamespaces'][ns] = dict(representativePID=int(path.name), sockets=listening)
    except FileNotFoundError:
        result['networkNamespaces'][ns] = dict(representativePID=int(path.name), endedDuringRead=True)
result['namedNetworkNamespaces'] = call(['ip', 'netns', 'list'])
result['fixtureNetworkNamespacesAbsent'] = all(ns not in result['networkNamespaces'] for ns in (
    'net:[4026532632]', 'net:[4026532700]'))
production = {}
for user in (False, True):
    args = ['systemctl'] + (['--user'] if user else [])
    scope = 'user' if user else 'system'
    production[scope] = dict(
        units=call(args + ['list-units', '--all', '--plain', '--no-legend', 'vpn-aio-smartdns*', 'smartdns*']),
        unitFiles=call(args + ['list-unit-files', '--no-legend', 'vpn-aio-smartdns*', 'smartdns*']),
        controller=call(args + ['show', 'vpn-aio-smartdns-controller.service', '-p', 'LoadState', '-p', 'ActiveState', '-p', 'FragmentPath']))
result['productionSmartDNS'] = production
unitroots = ('/etc/systemd/system', '/run/systemd/system', '/usr/lib/systemd/system',
             '/etc/systemd/user', '/run/systemd/user', '/usr/lib/systemd/user',
             '/root/.config/systemd/user', '/run/user/0/systemd')
result['smartdnsUnitDiskFiles'] = []
for name in unitroots:
    root = Path(name)
    if root.is_dir():
        for p in root.rglob('*smartdns*'):
            result['smartdnsUnitDiskFiles'].append(dict(path=str(p), symlink=p.is_symlink(),
                                                        sha256=sha(p) if p.is_file() else None))
result['nativeGoWaitSignalSource'] = {}
for name in ('src/os/exec_unix.go', 'src/os/pidfd_linux.go', 'src/os/exec.go', 'VERSION'):
    path = TOOL / name
    body = path.read_text()
    result['nativeGoWaitSignalSource'][name] = dict(sha256=sha(path), text=body)
print(json.dumps(result, indent=2))
