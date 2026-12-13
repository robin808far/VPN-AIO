"""Opt-in Linux fixture: reuse one reaped PID inside a private PID namespace.

Never looks up a process to signal. The replacement belongs to this helper and
exits over its private socket. clone3(set_tid) avoids changing ns_last_pid or
racing another Go thread for the requested number.
"""
import ctypes
import json
import os
from pathlib import Path
import signal
import socket
import sys


def identity():
    stat = Path('/proc/self/stat').read_text().rsplit(')', 1)[1].split()
    return dict(pid=os.getpid(), ppid=os.getppid(), starttime=stat[19], uid=os.geteuid())


def send(value):
    print(json.dumps(value), flush=True)


def main():
    signal.alarm(40)
    desired = int(sys.argv[1])
    initial_ns = sys.argv[2]
    current_ns = os.readlink('/proc/self/ns/pid')
    assert os.environ.get('SMARTDNS_PID_REUSE_TEST') == '1'
    assert current_ns != initial_ns and current_ns == os.readlink('/proc/1/ns/pid')
    assert Path('/proc/1/comm').read_text().strip() == 'python3'
    assert desired > 1 and not Path('/proc/' + str(desired)).exists()
    assert os.uname().machine in ('x86_64', 'aarch64')
    parent, child = socket.socketpair()
    wanted = ctypes.c_int(desired)
    # Linux clone_args, version0..2 fields; flags0 gives fork semantics.
    class CloneArgs(ctypes.Structure):
        _fields_ = [(name, ctypes.c_uint64) for name in (
            'flags', 'pidfd', 'child_tid', 'parent_tid', 'exit_signal', 'stack',
            'stack_size', 'tls', 'set_tid', 'set_tid_size', 'cgroup')]
    args = CloneArgs(exit_signal=signal.SIGCHLD, set_tid=ctypes.addressof(wanted), set_tid_size=1)
    libc = ctypes.CDLL(None, use_errno=True)
    libc.syscall.restype = ctypes.c_long
    pid = libc.syscall(ctypes.c_long(435), ctypes.byref(args), ctypes.sizeof(args))
    if pid < 0:
        raise OSError(ctypes.get_errno(), 'clone3(set_tid) unavailable; no fallback or retry')
    if pid == 0:
        parent.close()
        signals = []
        signal.signal(signal.SIGTERM, lambda number, frame: signals.append(number))
        signal.alarm(30)
        try:
            while True:
                command = child.recv(64)
                if not command or command == b'quit':
                    break
                if command != b'ping':
                    os._exit(2)
                child.sendall(json.dumps(dict(**identity(), signals=signals)).encode())
        finally:
            child.close()
        os._exit(0)
    child.close()
    assert pid == desired
    parent.settimeout(5)
    try:
        send(dict(ready=True, replacementPID=pid, controllerPID=os.getpid(), pidNamespace=current_ns))
        for line in sys.stdin:
            command = line.strip()
            if command == 'quit':
                break
            assert command == 'ping'
            parent.sendall(b'ping')
            send(json.loads(parent.recv(8192)))
    finally:
        # EOF and quit terminate only the child created by this helper.
        try:
            parent.sendall(b'quit')
        except BrokenPipeError:
            pass
        parent.close()
        waited, status = os.waitpid(pid, 0)
        assert waited == pid and os.waitstatus_to_exitcode(status) == 0
    send(dict(cleaned=True, reapedPID=pid))


if __name__ == '__main__':
    main()
