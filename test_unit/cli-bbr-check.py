#!/usr/bin/env python3
"""Exercise the embedded CLI with fake sysctl/modprobe in a temporary directory.

No root, network access, real sysctl writes or additional packages are required.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile


MENU = Path(__file__).resolve().parents[1] / 'vpn-aio.sh'
BASH = shutil.which('bash')
assert BASH, 'bash is required'

SYSCTL = '''#!/usr/bin/env python3
import json, os, sys
from pathlib import Path
p = Path(os.environ['TEST_SYSCTL_STATE'])
s = json.loads(p.read_text())
args = sys.argv[1:]
if args[0] == '-n':
    print(s[args[1]])
elif args[:2] == ['-q', '-w']:
    key, value = args[2].split('=', 1)
    if args[2] == os.environ.get('TEST_SYSCTL_FAIL'):
        sys.exit(1)
    if args[2] != os.environ.get('TEST_SYSCTL_IGNORE'):
        s[key] = value
    p.write_text(json.dumps(s))
else:
    sys.exit('Unexpected sysctl invocation: ' + repr(args))
'''
MODPROBE = '''#!/usr/bin/env python3
import json, os, sys
from pathlib import Path
assert sys.argv[1:] == ['tcp_bbr']
if os.environ.get('TEST_MODPROBE_FAIL'):
    sys.exit(1)
p = Path(os.environ['TEST_SYSCTL_STATE'])
s = json.loads(p.read_text())
s['net.ipv4.tcp_available_congestion_control'] += ' bbr'
p.write_text(json.dumps(s))
'''


def check(name, condition):
    if not condition:
        raise AssertionError(name)
    print('PASS ' + name, flush=True)


with tempfile.TemporaryDirectory(prefix='vpn-aio-cli-check-') as scratch:
    root = Path(scratch)
    tools = root / 'bin'
    tools.mkdir()
    for name, content in (('sysctl', SYSCTL), ('modprobe', MODPROBE)):
        tool = tools / name
        tool.write_text(content)
        tool.chmod(0o755)
    state_file = root / 'state.json'
    config = root / 'sysctl.d' / '99-zz-vpn-aio-bbr.conf'
    env = dict(os.environ, PATH=str(tools) + os.pathsep + os.environ['PATH'],
               TEST_SYSCTL_STATE=str(state_file), TEST_BBR_CONFIG=str(config), NO_COLOR='1')
    baseline = {'net.ipv4.tcp_congestion_control': 'cubic',
                'net.core.default_qdisc': 'fq_codel',
                'net.ipv4.tcp_available_congestion_control': 'reno cubic bbr'}

    def reset(**overrides):
        if config.is_symlink() or config.exists():
            config.unlink()
        state_file.write_text(json.dumps(dict(baseline, **overrides)))

    def state():
        return json.loads(state_file.read_text())

    def run(command, stdin='', extra=None, success=True):
        script = 'source "$1"; bbr_config_file() { printf "%s" "$TEST_BBR_CONFIG"; }; ' + command
        result = subprocess.run([BASH, '-c', script, 'cli-check', str(MENU)],
                                env=dict(env, **(extra or {})), input=stdin,
                                text=True, capture_output=True, timeout=15)
        if (result.returncode == 0) != success:
            raise AssertionError(f'{command}: {result.returncode}\n{result.stdout}\n{result.stderr}')
        return result.stdout + result.stderr

    reset()
    check('sourcing menu changes no sysctl or config', run(':') == '' and state() == baseline and not config.exists())
    output = run('bbr_set enable')
    enabled = config.read_text()
    check('enable verifies runtime BBR and fq', state()['net.ipv4.tcp_congestion_control'] == 'bbr'
          and state()['net.core.default_qdisc'] == 'fq' and 'BBR enabled.' in output)
    check('enable persists only the two requested sysctls',
          [line for line in enabled.splitlines() if line and not line.startswith('#')] ==
          ['net.core.default_qdisc = fq', 'net.ipv4.tcp_congestion_control = bbr'])
    run('bbr_set enable')
    check('repeated enable retains original settings', config.read_text() == enabled)
    output = run('bbr_set disable')
    check('disable restores original algorithm and qdisc', state() == baseline and 'BBR disabled.' in output)
    disabled = config.read_text()
    check('disabled choice persists across reboot', 'net.ipv4.tcp_congestion_control = cubic' in disabled
          and 'net.core.default_qdisc = fq_codel' in disabled)
    run('bbr_set disable')
    check('repeated disable is idempotent', config.read_text() == disabled and state() == baseline)

    reset(**{'net.ipv4.tcp_congestion_control': 'bbr'})
    run('bbr_set disable')
    check('disable preexisting BBR selects cubic', state()['net.ipv4.tcp_congestion_control'] == 'cubic')
    reset(**{'net.ipv4.tcp_congestion_control': 'bbr',
             'net.ipv4.tcp_available_congestion_control': 'reno bbr'})
    run('bbr_set disable')
    check('disable falls back to reno without cubic', state()['net.ipv4.tcp_congestion_control'] == 'reno')
    reset(**{'net.ipv4.tcp_available_congestion_control': 'reno cubic'})
    run('bbr_set enable')
    check('loads BBR module only when needed', state()['net.ipv4.tcp_congestion_control'] == 'bbr')
    reset(**{'net.ipv4.tcp_available_congestion_control': 'reno cubic'})
    before = state()
    output = run('bbr_set enable', extra={'TEST_MODPROBE_FAIL': '1'}, success=False)
    check('unsupported kernel leaves sysctl and config untouched', state() == before and not config.exists()
          and 'does not provide BBR' in output)

    for failure in ('net.core.default_qdisc=fq', 'net.ipv4.tcp_congestion_control=bbr'):
        reset()
        run('bbr_set enable', extra={'TEST_SYSCTL_FAIL': failure}, success=False)
        check('rollback after failed ' + failure, state() == baseline and not config.exists())
    reset()
    run('bbr_set enable', extra={'TEST_SYSCTL_IGNORE': 'net.ipv4.tcp_congestion_control=bbr'}, success=False)
    check('read-back rejects false success and rolls back', state() == baseline and not config.exists())
    reset()
    run('mv() { return 1; }; bbr_set enable', success=False)
    check('save failure rolls back runtime', state() == baseline and not config.exists())
    reset()
    run('bbr_set enable')
    before = state()
    run('bbr_set disable', extra={'TEST_SYSCTL_FAIL': 'net.ipv4.tcp_congestion_control=cubic'}, success=False)
    check('failed disable retains enabled configuration and runtime', state() == before and config.read_text() == enabled)

    reset()
    config.write_text('# operator-owned sentinel\n')
    run('bbr_set enable', success=False)
    check('preserves unowned drop-in', config.read_text() == '# operator-owned sentinel\n' and state() == baseline)
    config.unlink()
    target = root / 'operator.conf'
    target.write_text('# operator-owned target\n')
    config.symlink_to(target)
    run('bbr_set enable', success=False)
    check('refuses symlink drop-in', target.read_text() == '# operator-owned target\n' and state() == baseline)
    reset()
    config.write_text('# VPN-AIO BBR settings\n# previous_congestion_control=$(touch bad)\n# previous_qdisc=fq\n')
    run('bbr_set disable', success=False)
    check('rejects malformed saved values without evaluating shell', state() == baseline)

    for choice in ('', '0\n', 'invalid\n'):
        reset()
        run('item_bbr', stdin=choice)
        check('cancel/EOF/invalid choice changes nothing: ' + repr(choice), state() == baseline and not config.exists())
    reset()
    run('item_bbr', stdin='1\n')
    check('submenu 1 enables BBR', state()['net.ipv4.tcp_congestion_control'] == 'bbr')
    run('item_bbr', stdin='2\n')
    check('submenu 2 disables BBR', state() == baseline)
    reset()
    output = run('info_get() { printf "fixture"; }; menu_loop', stdin='18\n1\n\n0\n')
    check('main menu item 18 dispatches BBR submenu', '18) BBR Settings' in output and 'choose [0-18]' in output
          and state()['net.ipv4.tcp_congestion_control'] == 'bbr')
    check('temporary sysctl files cleaned up', not list(config.parent.glob('*.conf.*')))
