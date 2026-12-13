import importlib.util
import json
from pathlib import Path
import shlex
import subprocess
import sys
import tarfile

BASE = Path(__file__).parent
spec = importlib.util.spec_from_file_location('intake', BASE/'intake.py')
intake = importlib.util.module_from_spec(spec)
spec.loader.exec_module(intake)
ROOT = intake.ROOT
SSH = ['ssh','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10','ubuntutest1']
SCP = ['scp','-o','BatchMode=yes','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10']
REMOTE = '/tmp/smartdns-p0a-gaps-20261213-2155'


def main():
    name, selection = sys.argv[1:3]
    assert name.replace('-','').isalnum()
    directory = BASE/name
    directory.mkdir()
    module = ROOT/'smartdns'
    files = sorted(p for p in module.rglob('*') if p.is_file() and p.name!='SHA256SUMS' and
                   not p.relative_to(module).as_posix().startswith('tests/evidence/'))
    source = {p.relative_to(module).as_posix():intake.sha(p) for p in files}
    with tarfile.open(directory/'source.tar.gz', 'w:gz') as bundle:
        for path in files:
            bundle.add(path, arcname=path.relative_to(module).as_posix(), recursive=False)
    if selection == 'pid':
        commands = [dict(name='pid-reuse-native',args=['test','-mod=readonly','-vet=off','-count=1','-timeout=60s','-json','./internal/lifecycle','-run','^TestProcessManagerDeterministicPIDReuse$'],timeout=100)]
    elif selection == 'systemd-build':
        commands = [dict(name='systemd-test-compile',args=['test','-mod=readonly','-vet=off','-c','-o',REMOTE+'/bin/'+name+'.test','./tests/integration'],timeout=100)]
    else:
        raise ValueError(selection)
    intake.save(directory/'input.json',dict(sourceSHA256=source,archiveSHA256=intake.sha(directory/'source.tar.gz'),commands=commands))
    (directory/'native-new.py').write_bytes((BASE/'native-new.py').read_bytes())
    remote = REMOTE+'/'+name
    steps = [('mkdir',[*SSH,'umask 077; mkdir '+remote],20),
             ('transfer',[*SCP,str(directory/'source.tar.gz'),str(directory/'input.json'),str(directory/'native-new.py'),'ubuntutest1:'+remote+'/'],40),
             ('prepare',[*SSH,'python3 -B '+remote+'/native-new.py prepare '+name],40),
             ('execute',[*SSH,'timeout -k 10s 180s python3 -B '+remote+'/native-new.py launch '+name],195)]
    exitcode = 0
    for step,argv,timeout in steps:
        old = intake.BASE
        intake.BASE = directory
        try:
            p = intake.capture(step,argv,timeout)
        finally:
            intake.BASE = old
        print(step,p.returncode,p.stdout.decode(errors='replace'),p.stderr.decode(errors='replace'),flush=True)
        if p.returncode:
            exitcode = p.returncode
            break
    p = subprocess.run([*SCP,'-r','ubuntutest1:'+remote,str(directory/'evidence')],capture_output=True,timeout=60)
    if p.returncode:
        print(p.stderr.decode());raise SystemExit(p.returncode)
    evidence = directory/'evidence'
    result = json.loads((evidence/'result.json').read_text())
    assert result['sourceSHA256'] == source
    for record in result['commands']:
        assert intake.sha(evidence/(record['name']+'.log')) == record['logSHA256']
    print(json.dumps({'commands':result['commands'],'sourceCount':len(source),'sourceMatches':result['sourceSHA256']==source},indent=2))
    raise SystemExit(exitcode)


if __name__ == '__main__':
    main()
