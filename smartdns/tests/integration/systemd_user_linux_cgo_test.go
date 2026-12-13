//go:build linux && cgo

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
)

const (
	systemdUserCTL       = "/tmp/smartdns-p0a-acceptance-20261212-1855/bin/host-final/smartdnsctl"
	systemdUserDaemon    = "/tmp/smartdns-p0a-acceptance-20261212-1855/bin/host-final/smartdnsd"
	systemdUserCTLPin    = "3f5c003a835f49819d63bdc67b7f62193dc0fc1ad8c1ca4a08e4c3b00c02682b"
	systemdUserDaemonPin = "11fe8f0b01c1fcdaa7691ade1bb44589a389e78d37c90d14f979632f65016741"
	systemdUserExitName  = ".smartdns-systemd-exit.json"
)

// This opt-in test consumes the final trusted native binaries, never a build
// helper. Its caller must supply a private network/mount wrapper with the host
// PID view, the existing same-UID user bus, and an owned 0700 short directory in
// SMARTDNS_SYSTEMD_TMPDIR. Only a random transient user unit is ever controlled.
func TestSystemdTemporaryUserUnitHostLifecycle(t *testing.T) {
	if os.Getenv("SMARTDNS_SYSTEMD_TEST") != "1" {
		t.Skip("BLOCKED: temporary systemd user-unit acceptance requires SMARTDNS_SYSTEMD_TEST=1 and an isolated native wrapper")
	}
	ctlInfo := systemdUserPinned(t, "SMARTDNS_SYSTEMD_CTL", systemdUserCTL, systemdUserCTLPin)
	daemonInfo := systemdUserPinned(t, "SMARTDNS_SYSTEMD_DAEMON", systemdUserDaemon, systemdUserDaemonPin)
	parentNamespaces := systemdUserNamespaces(t, os.Getpid())
	initialNamespaces := systemdUserNamespaces(t, 1)
	if parentNamespaces[0] == initialNamespaces[0] || parentNamespaces[1] == initialNamespaces[1] {
		t.Fatal("BLOCKED: caller must have private network and mount namespaces before fixture helpers run; retain the host PID view")
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatalf("BLOCKED: caller network interface evidence unavailable: %v", err)
	}
	loopbackReady := false
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			t.Fatalf("BLOCKED: caller interface %s address evidence unavailable: %v", iface.Name, err)
		}
		if iface.Name == "lo" {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback == 0 {
				t.Fatalf("BLOCKED: caller loopback must be UP and loopback: flags=%s addresses=%v", iface.Flags, addresses)
			}
			loopbackReady = true
			t.Logf("SYSTEMD_PARENT_LOOPBACK name=%s flags=%s addresses=%v", iface.Name, iface.Flags, addresses)
			continue
		}
		// Linux may create these unconfigured kernel fallback devices in a
		// fresh namespace when the corresponding modules are already loaded.
		switch iface.Name {
		case "gre0", "gretap0", "erspan0":
			if iface.Flags&net.FlagUp != 0 || len(addresses) != 0 {
				t.Fatalf("BLOCKED: caller kernel fallback must be DOWN and unaddressed: name=%s flags=%s addresses=%v", iface.Name, iface.Flags, addresses)
			}
			t.Logf("SYSTEMD_PARENT_INACTIVE_KERNEL_FALLBACK name=%s flags=%s addresses=%v", iface.Name, iface.Flags, addresses)
		default:
			t.Fatalf("BLOCKED: unexpected caller network interface before fixture construction: name=%s flags=%s addresses=%v", iface.Name, iface.Flags, addresses)
		}
	}
	if !loopbackReady {
		t.Fatal("BLOCKED: caller network has no UP loopback interface before fixture construction")
	}

	tempBase := os.Getenv("SMARTDNS_SYSTEMD_TMPDIR")
	systemdUserPrivateDir(t, tempBase)
	// Both existing fixture helpers honor TMPDIR. Their brief loopback port
	// reservation consequently remains inside the already verified wrapper.
	t.Setenv("TMPDIR", tempBase)
	runtimeDir := "/run/user/" + strconv.Itoa(os.Geteuid())
	if os.Getenv("XDG_RUNTIME_DIR") != runtimeDir || os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "unix:path="+runtimeDir+"/bus" {
		t.Fatal("BLOCKED: explicit XDG_RUNTIME_DIR and DBUS_SESSION_BUS_ADDRESS must name the existing same-UID /run/user/UID/bus")
	}
	bus, err := os.Lstat(filepath.Join(runtimeDir, "bus"))
	if err != nil || bus.Mode()&os.ModeSocket == 0 {
		t.Fatalf("BLOCKED: existing user bus socket unavailable: %v", err)
	}
	if stat, ok := bus.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		t.Fatal("BLOCKED: user bus socket is not owned by the invoking UID")
	}
	tools := &systemdUserTools{env: []string{
		"LANG=C", "LC_ALL=C", "SYSTEMD_PAGER=cat", "SYSTEMD_COLORS=0",
		"XDG_RUNTIME_DIR=" + runtimeDir, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + runtimeDir + "/bus",
	}}
	for _, tool := range []struct {
		name string
		path *string
	}{{"systemctl", &tools.control}, {"systemd-run", &tools.run}, {"journalctl", &tools.journal}} {
		*tool.path, err = exec.LookPath(tool.name)
		if err != nil || !filepath.IsAbs(*tool.path) {
			t.Fatalf("BLOCKED: existing %s executable unavailable: %v", tool.name, err)
		}
	}
	python, err := os.Stat("/usr/bin/python3")
	if err != nil || !python.Mode().IsRegular() || python.Mode().Perm()&0111 == 0 || python.Mode().Perm()&0022 != 0 {
		t.Fatalf("BLOCKED: existing /usr/bin/python3 exit recorder unavailable/unsafe: %v", err)
	}

	var fixtureRoot string
	t.Cleanup(func() {
		if fixtureRoot != "" {
			if _, err := os.Lstat(fixtureRoot); !os.IsNotExist(err) {
				t.Errorf("short fixture directory remains after helper cleanup: %v", err)
			} else {
				t.Logf("SYSTEMD_FIXTURE_REMOVED root=%s", fixtureRoot)
			}
		}
	})
	g := processQAGroupFor(t, systemdUserDaemon, systemdUserDaemonPin, contract.RoleRelay)
	hostShortGroup(t, g, contract.RoleRelay)
	fixtureRoot = g.options.ScopeRoot
	systemdUserPrivateDir(t, fixtureRoot)
	if filepath.Dir(fixtureRoot) != tempBase || len(filepath.Join(fixtureRoot, ".smartdns-host.sock")) > 107 {
		t.Fatal("BLOCKED: short fixture must remain directly inside SMARTDNS_SYSTEMD_TMPDIR with a Unix socket path of at most 107 bytes")
	}
	f := hostSignalInventory(t, g, contract.RoleRelay)
	target, cfg := f.inventory.Targets[0], g.configs[contract.RoleRelay]
	socket := filepath.Join(fixtureRoot, ".smartdns-host.sock")
	exitReceipt := filepath.Join(fixtureRoot, systemdUserExitName)
	locks := []string{filepath.Join(fixtureRoot, ".smartdns-process.lock"), filepath.Join(cfg.StateDir, "owner.lock"), filepath.Join(f.inventory.JournalDir, "owner.lock")}
	unit := "smartdns-p0a-" + processQAID(t) + ".service"
	before, err := tools.show(unit)
	if err != nil || before["LoadState"] != "not-found" {
		t.Fatalf("BLOCKED: random unit name must be absent before claiming it: %v %v", before, err)
	}
	t.Logf("SYSTEMD_FIXTURE_CREATED unit=%s root=%s inventory=%s ctl_sha256=%s daemon_sha256=%s parent_net=%s parent_mnt=%s", unit, fixtureRoot, f.file, systemdUserCTLPin, systemdUserDaemonPin, parentNamespaces[0], parentNamespaces[1])

	// PIDs and start times are observations only: no FindProcess, signal, kill,
	// pidfile or process-name lookup may turn them into a cleanup capability.
	var observed []systemdUserProcess
	t.Cleanup(func() {
		if t.Failed() {
			tools.diagnostics(t, unit)
		}
		if err := tools.stop(unit); err != nil {
			t.Errorf("exact temporary user-unit cleanup: %v", err)
		}
		for _, process := range observed {
			if err := systemdUserGone(process); err != nil {
				t.Errorf("temporary unit process cleanup: %v", err)
			}
		}
		if _, err := os.Lstat(socket); !os.IsNotExist(err) {
			t.Errorf("temporary unit left its Unix endpoint: %v", err)
		}
		state, err := tools.show(unit)
		if err != nil || state["LoadState"] != "not-found" && (state["ActiveState"] != "inactive" || state["MainPID"] != "0") {
			t.Errorf("temporary unit is not collected/inactive after cleanup: %v %v", state, err)
		}
		t.Logf("SYSTEMD_UNIT_CLEANUP unit=%s load=%s active=%s observed_processes=%d", unit, state["LoadState"], state["ActiveState"], len(observed))
	}) // registered before the first systemd-run, including uncertain-start errors

	startOwner := func(reopen bool) systemdUserProcess {
		t.Helper()
		if _, err := os.Lstat(exitReceipt); !os.IsNotExist(err) {
			t.Fatalf("exit recorder must have a fresh absent path before owner start: %v", err)
		}
		if reopen {
			state, err := tools.show(unit)
			if err != nil {
				t.Fatal(err)
			}
			if state["LoadState"] == "not-found" {
				t.Logf("SYSTEMD_OWNER_REOPEN unit=%s method=recreate-collected-transient", unit)
				err = tools.start(unit, fixtureRoot, f.file)
			} else {
				_, err = tools.command(15*time.Second, tools.control, "--user", "--no-pager", "restart", unit)
				if err != nil {
					// --collect can win the race between show and restart. Only
					// confirmed absence permits recreating this same random unit.
					if current, showErr := tools.show(unit); showErr == nil && current["LoadState"] == "not-found" {
						err = tools.start(unit, fixtureRoot, f.file)
					}
				}
				t.Logf("SYSTEMD_OWNER_REOPEN unit=%s method=restart-or-recreate-after-collection", unit)
			}
			if err != nil {
				t.Fatal(err)
			}
		} else if err := tools.start(unit, fixtureRoot, f.file); err != nil {
			t.Fatal(err)
		}
		properties, err := tools.show(unit)
		if err != nil {
			t.Fatal(err)
		}
		pid := systemdUserAssertProperties(t, properties, unit, fixtureRoot)
		owner := systemdUserVerifyProcess(t, pid, 0, ctlInfo, []string{systemdUserCTL, "host", "serve", "--file", f.file})
		observed = append(observed, owner)
		managerNamespaces := systemdUserManager(t, owner.state.parentPID)
		ownerNamespaces := systemdUserNamespaces(t, pid)
		for index, name := range []string{"net", "mnt"} {
			if ownerNamespaces[index] == parentNamespaces[index] || ownerNamespaces[index] == managerNamespaces[index] {
				t.Fatalf("BLOCKED: temporary owner did not obtain its own %s namespace", name)
			}
		}
		systemdUserCgroup(t, pid, properties["ControlGroup"])
		systemdUserHardened(t, pid)
		cwd, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
		if err != nil || cwd != fixtureRoot {
			t.Fatalf("systemd owner cwd is outside its fixture: %q %v", cwd, err)
		}
		systemdUserWaitHost(t, f)
		if children := systemdUserChildren(t, owner); len(children) != 0 {
			t.Fatalf("fresh systemd owner implicitly started/adopted children: %v", children)
		}
		endpoint, err := os.Lstat(socket)
		if err != nil || endpoint.Mode()&os.ModeSocket == 0 || endpoint.Mode().Perm() != 0600 {
			t.Fatalf("systemd owner endpoint is not a private Unix socket: %v", err)
		}
		t.Logf("SYSTEMD_OWNER_VERIFIED unit=%s pid=%d started=%s manager_pid=%d net=%s mnt=%s manager_net=%s manager_mnt=%s", unit, pid, owner.state.started, owner.state.parentPID, ownerNamespaces[0], ownerNamespaces[1], managerNamespaces[0], managerNamespaces[1])
		return owner
	}
	assertResult := func(action, request, runtime, state string, wantCode int) lifecycle.HostResult {
		t.Helper()
		result, code := f.call(t, systemdUserCTL, action, target.ID, request)
		control := "stopped"
		if runtime == "running" {
			control = "ready"
		}
		if code != wantCode || result.Format != 1 || result.TargetID != target.ID || result.Role != target.Role || result.Action != action || result.Runtime != runtime || result.State != state || result.Health.Control != control || result.Health.Data != "not_available" || result.Error != "" {
			t.Fatalf("systemd host %s: %+v exit=%d, want runtime=%s state=%s exit=%d", action, result, code, runtime, state, wantCode)
		}
		if request == "" && result.OperationID != "" || request != "" && !contract.ValidID(result.OperationID) {
			t.Fatalf("systemd host %s returned incorrect observation/operation identity: %+v", action, result)
		}
		return result
	}
	assertDrained := func(owner systemdUserProcess) os.FileInfo {
		t.Helper()
		if err := tools.stop(unit); err != nil {
			t.Fatal(err)
		}
		// --collect may erase systemctl's exit fields. The post-stop receipt
		// must positively identify a clean exit even when the unit is gone.
		exitInfo := systemdUserVerifyExit(t, exitReceipt, owner)
		for _, process := range observed {
			if err := systemdUserGone(process); err != nil {
				t.Fatal(err)
			}
		}
		for _, lock := range locks {
			hostSignalLock(t, lock, false)
		}
		if _, err := os.Lstat(socket); !os.IsNotExist(err) {
			t.Fatalf("systemctl stop did not unlink the host socket: %v", err)
		}
		t.Logf("SYSTEMD_STOP_DRAINED unit=%s owner_pid=%d daemon_gone=true scope_lock=released daemon_lock=released journal_lock=released socket=absent", unit, owner.pid)
		return exitInfo
	}

	first := startOwner(false)
	assertResult("status", "", "stopped", "observed", 0)
	assertResult("start", processQAID(t), "running", "succeeded", 0)
	children := systemdUserChildren(t, first)
	if len(children) != 1 {
		t.Fatalf("systemd foreground owner has %d children, want one actual smartdnsd", len(children))
	}
	daemon := systemdUserVerifyProcess(t, children[0], first.pid, daemonInfo, []string{systemdUserDaemon, "--config", g.files[target.Role]})
	observed = append(observed, daemon)
	if got, want := systemdUserNamespaces(t, daemon.pid), systemdUserNamespaces(t, first.pid); got != want {
		t.Fatalf("daemon escaped its owner's private namespaces: got=%v want=%v", got, want)
	}
	properties, err := tools.show(unit)
	if err != nil || properties["MainPID"] != strconv.Itoa(first.pid) {
		t.Fatalf("unit owner changed during daemon observation: %v %v", properties, err)
	}
	systemdUserCgroup(t, daemon.pid, properties["ControlGroup"])
	systemdUserHardened(t, daemon.pid)
	assertResult("status", "", "running", "observed", 0)
	assertResult("health", "", "running", "observed", 0)
	for _, lock := range locks {
		hostSignalLock(t, lock, true)
	}
	t.Logf("SYSTEMD_DAEMON_VERIFIED unit=%s owner_pid=%d daemon_pid=%d daemon_started=%s management=ready data=not_available", unit, first.pid, daemon.pid, daemon.state.started)
	// mixed delivers systemd's initial SIGTERM only to the foreground owner.
	// Socket unlink plus released locks and a gone child witness its own drain.
	firstReceipt := assertDrained(first)
	currentReceipt, err := os.Lstat(exitReceipt)
	if err != nil || !os.SameFile(firstReceipt, currentReceipt) {
		t.Fatalf("verified first exit receipt changed before owner reopen: %v", err)
	}
	if err := os.Remove(exitReceipt); err != nil {
		t.Fatalf("remove only the verified first exit receipt: %v", err)
	}
	second := startOwner(true)
	if second.pid == first.pid && second.state.started == first.state.started {
		t.Fatal("reopened systemd unit retained its old owner")
	}
	for range 2 {
		assertResult("status", "", "stopped", "observed", 0)
		assertResult("health", "", "stopped", "observed", 1)
		if children := systemdUserChildren(t, second); len(children) != 0 {
			t.Fatalf("reopened owner replayed/adopted a daemon: %v", children)
		}
		hostSignalLock(t, locks[0], true)
		hostSignalLock(t, locks[1], false)
		hostSignalLock(t, locks[2], true)
	}
	// Exercise the real stop client against an empty owner without replaying
	// the old CLI journey or starting another daemon.
	assertResult("stop", processQAID(t), "stopped", "succeeded", 0)
	assertDrained(second)
	t.Logf("SYSTEMD_RUNTIME_ACCEPTED unit=%s explicit_start=true unit_stop_drained=true reopened_owner=stopped no_autostart=true; temporary management-only runtime, no install/boot acceptance", unit)
}

type systemdUserTools struct {
	control, run, journal string
	env                   []string
}

func (s *systemdUserTools) command(timeout time.Duration, executable string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Env, cmd.WaitDelay = s.env, time.Second
	var out, errs processOwnerCrashOutput
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return out.String(), fmt.Errorf("%s %v: %w; stderr=%s", filepath.Base(executable), args, err, errs.String())
	}
	return out.String(), nil
}

func (s *systemdUserTools) show(unit string) (map[string]string, error) {
	const properties = "Id,LoadState,ActiveState,SubState,Transient,Type,Restart,RuntimeMaxUSec,TimeoutStopUSec,KillMode,UMask,NoNewPrivileges,PrivateNetwork,ProtectSystem,ReadWritePaths,TasksMax,MemoryMax,MainPID,ControlGroup,Result,ExecMainCode,ExecMainStatus,WorkingDirectory,CollectMode"
	out, err := s.command(5*time.Second, s.control, "--user", "--no-pager", "--property="+properties, "show", unit)
	result := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			result[key] = value
		}
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && (result["LoadState"] == "not-found" || strings.Contains(err.Error(), "Unit "+unit+" could not be found.")) {
			return map[string]string{"LoadState": "not-found"}, nil
		}
	}
	return result, err
}

func (s *systemdUserTools) start(unit, root, inventory string) error {
	args := []string{"--user", "--unit=" + unit, "--collect"}
	// Fixed Python argv, no shell or environment expansion. Only systemd's
	// three exit-result fields enter an exclusive 0600 file inside the fixture;
	// -I/-S/-B exclude user/site configuration and bytecode writes.
	const recorder = `import json,os,sys; data=json.dumps({k:os.environ.get(k,'') for k in ('SERVICE_RESULT','EXIT_CODE','EXIT_STATUS')},separators=(',',':')).encode('ascii'); assert len(data)<=512; fd=os.open(sys.argv[1],os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600); f=os.fdopen(fd,'wb'); f.write(data); f.flush(); os.fsync(f.fileno()); f.close()`
	for _, property := range []string{
		"Type=exec", "Restart=no", "RuntimeMaxSec=90s", "TimeoutStopSec=10s", "KillMode=mixed",
		"UMask=0077", "NoNewPrivileges=yes", "PrivateNetwork=yes", "ProtectSystem=strict",
		"ReadWritePaths=" + root, "TasksMax=64", "MemoryMax=256M", "WorkingDirectory=" + root,
		`ExecStopPost=/usr/bin/python3 -I -S -B -c "` + recorder + `" ` + filepath.Join(root, systemdUserExitName),
	} {
		args = append(args, "--property="+property)
	}
	args = append(args, "--setenv=LANG=C", "--setenv=HOME="+root, "--setenv=TMPDIR="+root,
		"--", systemdUserCTL, "host", "serve", "--file", inventory)
	_, err := s.command(15*time.Second, s.run, args...)
	return err
}

func (s *systemdUserTools) stop(unit string) error {
	_, stopErr := s.command(15*time.Second, s.control, "--user", "--no-pager", "stop", unit)
	state, err := s.show(unit)
	if err != nil {
		return errors.Join(stopErr, err)
	}
	if state["LoadState"] == "not-found" {
		// Absence proves teardown only; deliberate stops also require the positive
		// ExecStopPost receipt. Command timeouts/transport errors stay blockers.
		var exit *exec.ExitError
		if stopErr == nil || errors.As(stopErr, &exit) && (strings.Contains(stopErr.Error(), "Unit "+unit+" not loaded.") || strings.Contains(stopErr.Error(), "Unit "+unit+" could not be found.")) {
			return nil
		}
		return stopErr
	}
	if stopErr != nil {
		return stopErr
	}
	if state["ActiveState"] != "inactive" || state["MainPID"] != "0" || state["Result"] != "success" || state["ExecMainCode"] != "1" || state["ExecMainStatus"] != "0" {
		return fmt.Errorf("temporary unit did not exit cleanly: %v", state)
	}
	return nil
}

func systemdUserVerifyExit(t *testing.T, path string, owner systemdUserProcess) os.FileInfo {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("missing post-stop exit receipt for owner %d: %v", owner.pid, err)
	}
	defer file.Close()
	info, err := file.Stat()
	current, pathErr := os.Lstat(path)
	if err != nil || pathErr != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || !os.SameFile(info, current) {
		t.Fatalf("unsafe/changed post-stop exit receipt for owner %d: %v %v", owner.pid, err, pathErr)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		t.Fatal("post-stop exit receipt has invalid ownership/link count")
	}
	body, err := io.ReadAll(io.LimitReader(file, 513))
	if err != nil || len(body) > 512 || !bytes.Equal(body, []byte(`{"SERVICE_RESULT":"success","EXIT_CODE":"exited","EXIT_STATUS":"0"}`)) {
		t.Fatalf("owner %d did not record a confirmed success/exited/0 result: receipt=%q error=%v", owner.pid, body, err)
	}
	digest := sha256.Sum256(body)
	t.Logf("SYSTEMD_EXIT_CONFIRMED owner_pid=%d owner_started=%s receipt=%s bytes=%d sha256=%x SERVICE_RESULT=success EXIT_CODE=exited EXIT_STATUS=0", owner.pid, owner.state.started, path, len(body), digest)
	return info
}

func (s *systemdUserTools) diagnostics(t *testing.T, unit string) {
	t.Helper()
	state, err := s.show(unit)
	t.Logf("bounded temporary-unit failure state unit=%s properties=%v error=%v", unit, state, err)
	out, err := s.command(5*time.Second, s.journal, "--user", "--user-unit="+unit, "--no-pager", "--quiet", "--lines=30", "--output=short-monotonic")
	t.Logf("bounded temporary-unit journal unit=%s error=%v\n%s", unit, err, out)
}

func systemdUserAssertProperties(t *testing.T, got map[string]string, unit, root string) int {
	t.Helper()
	want := map[string]string{
		"Id": unit, "LoadState": "loaded", "ActiveState": "active", "SubState": "running", "Transient": "yes",
		"Type": "exec", "Restart": "no", "TimeoutStopUSec": "10s", "KillMode": "mixed", "UMask": "0077",
		"NoNewPrivileges": "yes", "PrivateNetwork": "yes", "ProtectSystem": "strict", "ReadWritePaths": root,
		"TasksMax": "64", "MemoryMax": "268435456", "WorkingDirectory": root, "CollectMode": "inactive-or-failed",
	}
	for property, value := range want {
		if got[property] != value {
			t.Fatalf("BLOCKED: temporary unit property %s=%q, want %q; isolation is never relaxed", property, got[property], value)
		}
	}
	if got["RuntimeMaxUSec"] != "1min 30s" && got["RuntimeMaxUSec"] != "90s" {
		t.Fatalf("unexpected temporary-unit lifetime bound: %q", got["RuntimeMaxUSec"])
	}
	pid, err := strconv.Atoi(got["MainPID"])
	if err != nil || pid <= 1 || got["ControlGroup"] == "" {
		t.Fatalf("temporary unit has no observable MainPID/cgroup: %v", got)
	}
	return pid
}

func systemdUserPrivateDir(t *testing.T, path string) {
	t.Helper()
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.IndexFunc(path, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/_-.", r))
	}) >= 0 {
		t.Fatal("BLOCKED: trusted temporary directory must be an absolute clean path without systemd expansion/quoting characters")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		t.Fatalf("BLOCKED: trusted temporary directory has a symlink or is unavailable: %v", err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatalf("BLOCKED: trusted temporary directory must already exist with mode 0700: %v", err)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != uint32(os.Geteuid()) {
		t.Fatal("BLOCKED: trusted temporary directory is not owned by the invoking UID")
	}
}

func systemdUserPinned(t *testing.T, variable, path, pin string) os.FileInfo {
	t.Helper()
	if os.Getenv(variable) != path {
		t.Fatalf("BLOCKED: %s must explicitly select the trusted prebuilt path %s", variable, path)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		t.Fatalf("BLOCKED: trusted executable path is unavailable or contains a symlink: %v", err)
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("BLOCKED: trusted prebuilt executable unavailable: %v", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		t.Fatalf("BLOCKED: unsafe trusted executable: %v", err)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Nlink != 1 || stat.Uid != 0 && stat.Uid != uint32(os.Geteuid()) {
		t.Fatal("BLOCKED: trusted executable ownership/link count is invalid")
	}
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, (64<<20)+1))
	current, statErr := os.Lstat(path)
	if err != nil || statErr != nil || !os.SameFile(info, current) || size == 0 || size > 64<<20 || hex.EncodeToString(digest.Sum(nil)) != pin {
		t.Fatalf("BLOCKED: %s does not match the final trusted SHA256 pin", variable)
	}
	return info
}

type systemdUserProcess struct {
	pid   int
	state processOwnerCrashState
}

func systemdUserVerifyProcess(t *testing.T, pid, parent int, executable os.FileInfo, argv []string) systemdUserProcess {
	t.Helper()
	state, err := processOwnerCrashReadState(pid)
	if err != nil || pid <= 1 || state.state == "Z" || state.state == "X" || parent != 0 && state.parentPID != parent {
		t.Fatalf("systemd-observed PID is not the expected live process: pid=%d state=%+v error=%v", pid, state, err)
	}
	actual, err := os.Stat(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil || !os.SameFile(executable, actual) {
		t.Fatalf("systemd-observed PID %d does not execute the hashed trusted inode: %v", pid, err)
	}
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil || !reflect.DeepEqual(bytes.Split(bytes.TrimSuffix(body, []byte{0}), []byte{0}), systemdUserArgBytes(argv)) {
		t.Fatalf("systemd-observed PID %d argv does not match the private fixture: %v", pid, err)
	}
	after, err := processOwnerCrashReadState(pid)
	// Running/sleeping state may change, but generation and parent must not.
	if err != nil || after.started != state.started || after.parentPID != state.parentPID || after.state == "Z" || after.state == "X" {
		t.Fatalf("systemd-observed PID %d changed identity during inspection: %v", pid, err)
	}
	return systemdUserProcess{pid: pid, state: state}
}

func systemdUserArgBytes(argv []string) [][]byte {
	result := make([][]byte, len(argv))
	for index, arg := range argv {
		result[index] = []byte(arg)
	}
	return result
}

func systemdUserNamespaces(t *testing.T, pid int) [2]string {
	t.Helper()
	var result [2]string
	for index, name := range []string{"net", "mnt"} {
		value, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/%s", pid, name))
		if err != nil || !strings.HasPrefix(value, name+":[") {
			t.Fatalf("BLOCKED: observed PID %d %s namespace unavailable: %v", pid, name, err)
		}
		result[index] = value
	}
	return result
}

func systemdUserManager(t *testing.T, pid int) [2]string {
	t.Helper()
	if pid <= 1 {
		t.Fatal("BLOCKED: temporary service has no observable existing user-manager parent")
	}
	executable, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil || filepath.Base(executable) != "systemd" {
		t.Fatalf("BLOCKED: temporary service parent is not the existing systemd user manager: %v", err)
	}
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil || !bytes.Contains(body, []byte("\x00--user\x00")) {
		t.Fatalf("BLOCKED: existing manager parent is not systemd --user: %v", err)
	}
	return systemdUserNamespaces(t, pid)
}

func systemdUserHardened(t *testing.T, pid int) {
	t.Helper()
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(body), "\n") {
		if key, value, ok := strings.Cut(line, ":"); ok {
			fields[key] = strings.TrimSpace(value)
		}
	}
	if fields["NoNewPrivs"] != "1" || fields["Umask"] != "0077" {
		t.Fatalf("observed process %d did not inherit NoNewPrivileges/UMask", pid)
	}
	uids := strings.Fields(fields["Uid"])
	if len(uids) != 4 {
		t.Fatal("observed process UID evidence unavailable")
	}
	for _, uid := range uids {
		if uid != strconv.Itoa(os.Geteuid()) {
			t.Fatalf("observed process %d changed UID", pid)
		}
	}
}

func systemdUserCgroup(t *testing.T, pid int, group string) {
	t.Helper()
	if !filepath.IsAbs(group) || filepath.Clean(group) != group || group == "/" {
		t.Fatal("BLOCKED: temporary user unit has no dedicated cgroup")
	}
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil || !strings.Contains("\n"+string(body), "\n0::"+group+"\n") {
		t.Fatalf("observed process %d is outside the temporary unit's unified cgroup: %v", pid, err)
	}
}

func systemdUserChildren(t *testing.T, owner systemdUserProcess) []int {
	t.Helper()
	paths, err := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", owner.pid))
	if err != nil || len(paths) == 0 {
		t.Fatalf("temporary unit owner's child evidence unavailable: %v", err)
	}
	seen := map[int]bool{}
	var children []int
	for _, path := range paths {
		body, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue // an owner Go thread may end between Glob and ReadFile
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range strings.Fields(string(body)) {
			pid, err := strconv.Atoi(value)
			if err != nil || pid <= 1 {
				t.Fatal("invalid temporary owner's child PID evidence")
			}
			if !seen[pid] {
				seen[pid] = true
				children = append(children, pid)
			}
		}
	}
	state, err := processOwnerCrashReadState(owner.pid)
	if err != nil || state.started != owner.state.started || state.state == "Z" || state.state == "X" {
		t.Fatalf("temporary owner ended/changed during child observation: %v", err)
	}
	return children
}

func systemdUserWaitHost(t *testing.T, fixture hostSignalFixture) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	for {
		probe, stop := context.WithTimeout(ctx, 300*time.Millisecond)
		result, err := lifecycle.CallHost(probe, fixture.file, "status", fixture.inventory.Targets[0].ID, "")
		stop()
		if err == nil {
			if result.Runtime != "stopped" || result.State != "observed" || result.OperationID != "" || result.Health.Control != "stopped" || result.Health.Data != "not_available" {
				t.Fatalf("new temporary systemd owner adopted/autostarted a daemon: %+v", result)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal("BLOCKED: temporary systemd owner's private Unix endpoint did not become ready")
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func systemdUserGone(process systemdUserProcess) error {
	state, err := processOwnerCrashReadState(process.pid)
	if os.IsNotExist(err) || err == nil && state.started != process.state.started {
		return nil // a reused number never authorizes inspecting/signalling its new owner
	}
	if err != nil {
		return fmt.Errorf("observe former temporary process %d: %w", process.pid, err)
	}
	return fmt.Errorf("temporary process pid=%d started=%s remains after unit stop (state=%s)", process.pid, process.state.started, state.state)
}
