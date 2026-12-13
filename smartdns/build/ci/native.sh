#!/usr/bin/env bash
# Called in a private mount/network/PID namespace after cache provisioning.
set -euo pipefail
# Go test temporary state must satisfy the module's private-directory contract.
# Set it here so caller/SSH/runner umask cannot make SQLite fixtures public.
umask 077
module=$1
report=$2
bin=$3
test "$(uname -s)" = Linux
test "$(uname -m)" = x86_64
test "$(readlink /proc/self/ns/mnt)" != "$SMARTDNS_INITIAL_MNT_NS"
test "$(readlink /proc/self/ns/net)" != "$SMARTDNS_INITIAL_NET_NS"
test "$(readlink /proc/self/ns/pid)" != "$SMARTDNS_INITIAL_PID_NS"
# These paths would disappear beneath the private temporary/runtime mounts.
for input in "$module" "$report" "$bin" "$GOCACHE" "$GOMODCACHE" "$GOPATH" \
  "$(go env GOROOT)" "$(command -v go)" "$(command -v "$(go env CC)")"; do
  case "$(realpath -m "$input")" in /tmp|/tmp/*|/run|/run/*) exit 3 ;; esac
done
mount --make-rprivate /
mount --bind "$module" "$module"
mount -o remount,bind,ro "$module"
mount --bind "$GOMODCACHE" "$GOMODCACHE"
mount -o remount,bind,ro "$GOMODCACHE"
mount -t tmpfs -o mode=1777,size=2G tmpfs /tmp
mount -t tmpfs -o mode=0755,size=16M tmpfs /run
ip link set lo up
export TMPDIR=/tmp GOTMPDIR=/tmp
export GOPROXY=off GOSUMDB=off GOVCS='*:off'
unset SMARTDNS_SYSTEMD_TEST SMARTDNS_PID_REUSE_TEST
# Only this existing ownership fixture requires root/chown. The full module
# suite runs after dropping privileges; its corresponding skip is paired with
# the separately required positive root result.
python3 -B "$module/build/ci/native.py" "$module" "$report" "$bin" root-fixture
chown -R "$SMARTDNS_RUN_UID:$SMARTDNS_RUN_GID" "$GOCACHE" "$report" "$bin"
exec setpriv --reuid="$SMARTDNS_RUN_UID" --regid="$SMARTDNS_RUN_GID" --clear-groups --no-new-privs \
  python3 -B "$module/build/ci/native.py" "$module" "$report" "$bin"
