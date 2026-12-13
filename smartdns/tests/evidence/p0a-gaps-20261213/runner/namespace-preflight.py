import json
import os
from pathlib import Path
import subprocess
import sys


if len(sys.argv) == 1:
    host = {n: os.readlink('/proc/self/ns/' + n) for n in ('pid', 'mnt', 'net')}
    p = subprocess.run(['unshare', '--mount', '--net', '--pid', '--fork', '--kill-child', '--mount-proc',
                        'python3', '-B', '-', json.dumps(host)], input=Path(__file__).read_bytes() if '__file__' in globals() and Path(__file__).is_file() else sys.stdin.buffer.read(),
                       capture_output=True, timeout=15)
    print(json.dumps(dict(rc=p.returncode, stdout=p.stdout.decode(), stderr=p.stderr.decode()), indent=2))
    raise SystemExit(p.returncode)

host = json.loads(sys.argv[1])
current = {n: os.readlink('/proc/self/ns/' + n) for n in ('pid', 'mnt', 'net')}
assert os.getpid() == 1 and all(current[n] != host[n] for n in current)
assert os.readlink('/proc/1/ns/pid') == current['pid']
assert Path('/proc/sys/kernel/ns_last_pid').is_file()
target = 12000
Path('/proc/sys/kernel/ns_last_pid').write_text(str(target - 1))
p = subprocess.Popen(['/usr/bin/true'])
pid = p.pid
assert p.wait(timeout=3) == 0
assert pid == target, (pid, target)
print(json.dumps(dict(pid=os.getpid(), hostNamespaces=host, privateNamespaces=current,
                     forcedHelperPID=pid, helperExit=0, scope='private PID namespace only',
                     initialPIDNamespaceUnchanged=True), indent=2))
