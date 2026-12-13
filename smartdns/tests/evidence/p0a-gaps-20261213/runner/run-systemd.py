import importlib.util
import json
from pathlib import Path
import subprocess
import sys

BASE = Path(__file__).parent
spec = importlib.util.spec_from_file_location('intake',BASE/'intake.py')
intake = importlib.util.module_from_spec(spec)
spec.loader.exec_module(intake)
SSH = ['ssh','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10','ubuntutest1']
SCP = ['scp','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10']
REMOTE = '/tmp/smartdns-p0a-gaps-20261213-2155'


def main():
    name = sys.argv[1]
    assert name.replace('-','').isalnum()
    local = BASE/name
    local.mkdir()
    runner = BASE/'systemd-runner.py'
    intake.BASE = local
    p = intake.capture('transfer',[*SCP,str(runner),'ubuntutest1:'+REMOTE+'/'],timeout=30)
    if p.returncode:
        raise SystemExit(p.returncode)
    p = intake.capture('execute',[*SSH,'timeout -k 10s 140s python3 -B '+REMOTE+'/systemd-runner.py launch '+name],timeout=155)
    print(p.stdout.decode(errors='replace'),p.stderr.decode(errors='replace'),flush=True)
    collect = intake.capture('collect',[*SCP,'-r','ubuntutest1:'+REMOTE+'/'+name,str(local/'evidence')],timeout=40)
    if collect.returncode:
        raise SystemExit(collect.returncode)
    result = json.loads((local/'evidence/result.json').read_text())
    assert intake.sha(local/'evidence/systemd-native.log')==result['logSHA256']
    print((local/'evidence/systemd-native.log').read_text(),flush=True)
    intake.BASE = BASE
    q = intake.capture(name+'-independent-cleanup',[*SSH,'python3 -B '+REMOTE+'/systemd-runner.py audit '+name],timeout=25)
    print(q.stdout.decode(errors='replace'),q.stderr.decode(errors='replace'),flush=True)
    raise SystemExit(p.returncode)


if __name__=='__main__':
    main()
