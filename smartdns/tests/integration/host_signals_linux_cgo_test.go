//go:build linux && cgo

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/robin808far/VPN-AIO/smartdns/internal/cli"
	"github.com/robin808far/VPN-AIO/smartdns/internal/contract"
	"github.com/robin808far/VPN-AIO/smartdns/internal/lifecycle"
	"github.com/robin808far/VPN-AIO/smartdns/internal/store"
)

type hostSignalFixture struct {
	group     *processQAGroup
	inventory lifecycle.HostInventory
	file      string
	body      []byte
}

func hostSignalBuild(t *testing.T) (executable, ctl, pin string) {
	t.Helper()
	module, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	goTool := os.Getenv("SMARTDNS_TEST_GO")
	if goTool == "" {
		goTool = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	args := []string{"build", "-mod=readonly", "-buildvcs=false"}
	// Match the parent's race selection in the actual owner and daemon, rather
	// than instrumenting only this test's client-side assertions.
	race := false
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "-race" && setting.Value == "true" {
				args = append(args, "-race")
				race = true
			}
		}
	}
	args = append(args, "-o", bin+string(filepath.Separator), "./cmd/smartdnsd", "./cmd/smartdnsctl")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, goTool, args...)
	build.Dir = module
	build.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=1", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	build.WaitDelay = 2 * time.Second
	var output processOwnerCrashOutput
	build.Stdout, build.Stderr = &output, &output
	if err := build.Run(); err != nil {
		t.Fatalf("build actual host CLIs: %v\n%s", err, output.String())
	}
	executable, ctl = filepath.Join(bin, "smartdnsd"), filepath.Join(bin, "smartdnsctl")
	for _, file := range []string{executable, ctl} {
		if err := os.Chmod(file, 0700); err != nil {
			t.Fatal(err)
		}
	}
	body, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(body)
	t.Logf("actual host/daemon build race instrumentation: %t", race)
	return executable, ctl, hex.EncodeToString(digest[:])
}

func hostSignalInventory(t *testing.T, g *processQAGroup, role contract.Role) hostSignalFixture {
	t.Helper()
	target := g.target(role)
	i := lifecycle.HostInventory{
		Format: 1, ScopeRoot: g.options.ScopeRoot, JournalDir: filepath.Join(g.options.ScopeRoot, "journal"),
		Executable: g.options.Executable, ExecutableSHA256: g.options.ExecutableSHA256,
		Credentials:    lifecycle.HostCredentials(g.options.HealthCredentials),
		Targets:        []lifecycle.HostTarget{{ID: target.ID, Role: role, BootstrapFile: g.files[role]}},
		StartTimeoutMS: 5000, StopTimeoutMS: 2000, KillTimeoutMS: 2000,
	}
	body, err := json.Marshal(i)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lifecycle.DecodeHostInventory(bytes.NewReader(body)); err != nil {
		t.Fatalf("invalid acceptance inventory: %v", err)
	}
	file := filepath.Join(i.ScopeRoot, "host.json")
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		current, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(body, current) {
			t.Errorf("immutable host inventory changed: %v", err)
		}
	})
	return hostSignalFixture{group: g, inventory: i, file: file, body: body}
}

func hostSignalCLI(t *testing.T, ctl string, args ...string) (lifecycle.HostResult, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ctl, append([]string{"host"}, args...)...)
	cmd.Env = []string{"LANG=C", "GORACE=atexit_sleep_ms=0"}
	cmd.WaitDelay = 2 * time.Second
	var out, errs processOwnerCrashOutput
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("host %s exceeded client command deadline: %v", args[0], ctx.Err())
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("host %s could not execute: %v", args[0], err)
		}
		code = exit.ExitCode()
	}
	var result lifecycle.HostResult
	if out.String() != "" {
		if err := json.Unmarshal([]byte(out.String()), &result); err != nil {
			t.Fatalf("host %s returned invalid JSON: %v\n%s", args[0], err, errs.String())
		}
	} else if code != 0 && !strings.Contains(errs.String(), "host_unavailable") {
		t.Fatalf("host %s failed without its bounded diagnostic: exit=%d %s", args[0], code, errs.String())
	}
	return result, code
}

func (f hostSignalFixture) call(t *testing.T, ctl, action, target, request string) (lifecycle.HostResult, int) {
	t.Helper()
	args := []string{action, "--file", f.file, "--target", target}
	if request != "" {
		args = append(args, "--request-id", request)
	}
	return hostSignalCLI(t, ctl, args...)
}

func hostSignalServe(t *testing.T, ctl string, f hostSignalFixture) *processOwnerCrashCommand {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, ctl, "host", "serve", "--file", f.file)
	cmd.Dir, cmd.Env = f.inventory.ScopeRoot, []string{"LANG=C", "GORACE=atexit_sleep_ms=0"}
	cmd.WaitDelay = 2 * time.Second
	output := new(processOwnerCrashOutput)
	cmd.Stdout, cmd.Stderr = output, output
	// Registered before command cleanup, so the complete output is inspected
	// after Wait even when this case intentionally terminates the owner.
	t.Cleanup(func() {
		if strings.Contains(output.String(), "WARNING: DATA RACE") {
			t.Errorf("actual foreground host reported a race:\n%s", output.String())
		}
	})
	owner := processOwnerCrashStart(t, cmd)
	readyCtx, readyCancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer readyCancel()
	for {
		probe, stop := context.WithTimeout(readyCtx, 500*time.Millisecond)
		result, err := lifecycle.CallHost(probe, f.file, "status", f.inventory.Targets[0].ID, "")
		stop()
		if err == nil {
			if result.Runtime != "stopped" || result.State != "observed" || result.OperationID != "" {
				t.Fatalf("serve adopted or replayed a child: %+v", result)
			}
			break
		}
		select {
		case <-owner.done:
			t.Fatalf("foreground host exited before readiness: %v\n%s", owner.waitErr, output.String())
		case <-readyCtx.Done():
			t.Fatalf("foreground host readiness deadline\n%s", output.String())
		case <-time.After(20 * time.Millisecond):
		}
	}
	socket, err := os.Lstat(filepath.Join(f.inventory.ScopeRoot, ".smartdns-host.sock"))
	if err != nil || socket.Mode()&os.ModeSocket == 0 || socket.Mode().Perm() != 0600 {
		t.Fatalf("host endpoint is not a private Unix socket: %v %v", socket, err)
	}
	return owner
}

func hostSignalWait(t *testing.T, owner *processOwnerCrashCommand, signal syscall.Signal) {
	t.Helper()
	if err := owner.cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	select {
	case <-owner.done:
	case <-time.After(7 * time.Second):
		t.Fatalf("foreground host did not complete Wait after %s", signal)
	}
	if signal == syscall.SIGTERM {
		if owner.waitErr != nil {
			t.Fatalf("SIGTERM did not drain the foreground host successfully: %v", owner.waitErr)
		}
		return
	}
	var exit *exec.ExitError
	if !errors.As(owner.waitErr, &exit) {
		t.Fatalf("host was not killed by %s: %v", signal, owner.waitErr)
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != signal {
		t.Fatalf("unexpected foreground host exit after %s: %v", signal, owner.waitErr)
	}
}

// Read only descendants of this test's retained foreground exec.Cmd. These PIDs
// are evidence, never handles used for signalling, Wait, adoption or cleanup.
func hostSignalChildren(t *testing.T, owner *processOwnerCrashCommand) []int {
	t.Helper()
	paths, err := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", owner.cmd.Process.Pid))
	if err != nil || len(paths) == 0 {
		t.Fatalf("retained foreground owner's children unavailable: %v", err)
	}
	seen := map[int]bool{}
	var result []int
	for _, path := range paths {
		body, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue // a Go worker thread may exit between Glob and ReadFile
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range strings.Fields(string(body)) {
			pid, err := strconv.Atoi(value)
			if err != nil || pid <= 1 {
				t.Fatal("invalid PID in retained owner's child list")
			}
			if !seen[pid] {
				seen[pid] = true
				result = append(result, pid)
			}
		}
	}
	select {
	case <-owner.done:
		t.Fatalf("foreground owner exited during child observation: %v", owner.waitErr)
	default:
	}
	return result
}

func hostSignalDaemon(t *testing.T, owner *processOwnerCrashCommand, f hostSignalFixture) (int, processOwnerCrashState) {
	t.Helper()
	children := hostSignalChildren(t, owner)
	if len(children) != 1 {
		t.Fatalf("foreground owner retained %d children, want exactly one", len(children))
	}
	target := f.inventory.Targets[0]
	state := processOwnerCrashVerifyDaemon(t, children[0], owner.cmd.Process.Pid, f.inventory.Executable, target.BootstrapFile)
	return children[0], state
}

func hostSignalLock(t *testing.T, path string, held bool) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("unsafe/missing lifetime lock %s: %v", filepath.Base(path), err)
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
			t.Fatal(err)
		}
		if held {
			t.Fatalf("live owner released %s", filepath.Base(path))
		}
	} else if !held || !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
		t.Fatalf("unexpected lifetime lock state %s held=%t: %v", filepath.Base(path), held, err)
	}
}

func hostSignalNoChild(t *testing.T, owner *processOwnerCrashCommand, f hostSignalFixture) {
	t.Helper()
	if children := hostSignalChildren(t, owner); len(children) != 0 {
		t.Fatalf("host created an unsolicited child: %v", children)
	}
	role := f.inventory.Targets[0].Role
	l, err := net.Listen("tcp", f.group.configs[role].Listen)
	if err != nil {
		t.Fatalf("stopped host target's listener is occupied: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}

// A read-only SQL connection observes the live journal without constructing a
// Store/Broker or invoking recovery. The actual owner already created WAL/SHM.
func hostSignalJournalRows(t *testing.T, dir string) [][6]string {
	t.Helper()
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "smartdns.db"))}
	q := u.Query()
	q.Set("mode", "ro")
	q.Set("_query_only", "1")
	q.Set("_busy_timeout", "1000")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, "SELECT id,actor,idempotency_key,target_id,state,document FROM operations ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := make([][6]string, 0)
	for rows.Next() {
		var row [6]string
		if err := rows.Scan(&row[0], &row[1], &row[2], &row[3], &row[4], &row[5]); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

type hostSignalFile struct {
	mode os.FileMode
	size int64
	hash [sha256.Size]byte
}

func hostSignalSnapshot(t *testing.T, root string) map[string]hostSignalFile {
	t.Helper()
	result := map[string]hostSignalFile{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		file := hostSignalFile{mode: info.Mode(), size: info.Size()}
		if info.Mode().IsRegular() {
			if info.Mode().Perm() != 0600 {
				return fmt.Errorf("fixture file %s is not private", rel)
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			file.hash = sha256.Sum256(body)
		} else if info.IsDir() {
			if info.Mode().Perm() != 0700 {
				return fmt.Errorf("fixture directory %s is not private", rel)
			}
		} else if info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 {
			return fmt.Errorf("unexpected fixture special file %s", rel)
		}
		result[rel] = file
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestHostCLIOwnerSignalsAndCancellation(t *testing.T) {
	executable, ctl, pin := hostSignalBuild(t)
	witness := processQAGroupFor(t, executable, pin, contract.RoleController)
	witnessCfg := witness.configs[contract.RoleController]
	witnessCtx, witnessCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(witnessCancel)
	witnessCmd := exec.CommandContext(witnessCtx, executable, "--config", witness.files[witnessCfg.Role])
	witnessCmd.Dir, witnessCmd.Env = witness.options.ScopeRoot, []string{"LANG=C", "GORACE=atexit_sleep_ms=0"}
	witnessCmd.WaitDelay = 2 * time.Second
	witnessOutput := new(processOwnerCrashOutput)
	witnessCmd.Stdout, witnessCmd.Stderr = witnessOutput, witnessOutput
	t.Cleanup(func() {
		if strings.Contains(witnessOutput.String(), "WARNING: DATA RACE") {
			t.Errorf("actual witness daemon reported a race:\n%s", witnessOutput.String())
		}
	})
	witnessChild := processOwnerCrashStart(t, witnessCmd)
	ready, stopReady := context.WithTimeout(context.Background(), 7*time.Second)
	defer stopReady()
	for {
		if _, err := witness.status(ready, witnessCfg); err == nil {
			break
		}
		select {
		case <-witnessChild.done:
			t.Fatalf("independent real daemon exited: %v", witnessChild.waitErr)
		case <-ready.Done():
			t.Fatal("independent real daemon readiness deadline")
		case <-time.After(20 * time.Millisecond):
		}
	}
	assertWitness := func(t *testing.T) {
		t.Helper()
		select {
		case <-witnessChild.done:
			t.Fatalf("host operation signaled unrelated same-binary witness: %v", witnessChild.waitErr)
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := witness.status(ctx, witnessCfg); err != nil {
			t.Fatalf("unrelated witness lost authenticated readiness: %v", err)
		}
	}
	newFixture := func(t *testing.T) hostSignalFixture {
		t.Helper()
		g := processQAGroupFor(t, executable, pin, contract.RoleRelay)
		hostShortGroup(t, g, contract.RoleRelay)
		return hostSignalInventory(t, g, contract.RoleRelay)
	}

	t.Run("SIGTERM drains actual foreground owner and daemon", func(t *testing.T) {
		f := newFixture(t)
		target, cfg := f.inventory.Targets[0], f.group.configs[contract.RoleRelay]
		owner := hostSignalServe(t, ctl, f)
		start, code := f.call(t, ctl, "start", target.ID, processQAID(t))
		if code != 0 || start.State != "succeeded" || start.Runtime != "running" {
			t.Fatalf("real CLI start failed: %+v exit=%d", start, code)
		}
		pid, _ := hostSignalDaemon(t, owner, f)
		for _, lock := range []string{filepath.Join(f.inventory.ScopeRoot, ".smartdns-process.lock"), filepath.Join(cfg.StateDir, "owner.lock"), filepath.Join(f.inventory.JournalDir, "owner.lock")} {
			hostSignalLock(t, lock, true)
		}
		hostSignalWait(t, owner, syscall.SIGTERM)
		processQAReleased(t, pid, cfg.Listen)
		for _, lock := range []string{filepath.Join(f.inventory.ScopeRoot, ".smartdns-process.lock"), filepath.Join(cfg.StateDir, "owner.lock"), filepath.Join(f.inventory.JournalDir, "owner.lock")} {
			hostSignalLock(t, lock, false)
		}
		if _, err := os.Lstat(filepath.Join(f.inventory.ScopeRoot, ".smartdns-host.sock")); !os.IsNotExist(err) {
			t.Fatalf("SIGTERM left its endpoint behind: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		stored, err := store.ReadJournalOperation(ctx, f.inventory.JournalDir, start.OperationID)
		if err != nil || stored.State != "succeeded" {
			t.Fatalf("SIGTERM lost the confirmed operation: %+v %v", stored, err)
		}
		processQASQLIdentity(t, cfg)
		assertWitness(t)
	})

	t.Run("SIGKILL kills child and ownerless status cannot recover", func(t *testing.T) {
		f := newFixture(t)
		target, cfg := f.inventory.Targets[0], f.group.configs[contract.RoleRelay]
		owner := hostSignalServe(t, ctl, f)
		if r, code := f.call(t, ctl, "start", target.ID, processQAID(t)); code != 0 || r.State != "succeeded" {
			t.Fatalf("real CLI start failed: %+v exit=%d", r, code)
		}
		pid, before := hostSignalDaemon(t, owner, f)
		// Kill only the retained smartdnsctl handle. Its genuine smartdnsd child
		// must die from Pdeathsig without any test-side daemon signal or adoption.
		hostSignalWait(t, owner, syscall.SIGKILL)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for {
			state, err := processOwnerCrashReadState(pid)
			dead := os.IsNotExist(err)
			if err == nil {
				if state.started != before.started {
					t.Fatal("daemon PID reused before Pdeathsig death was established")
				}
				dead = state.state == "Z" || state.state == "X"
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if dead {
				l, err := net.Listen("tcp", cfg.Listen)
				if err == nil {
					if err := l.Close(); err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal("Pdeathsig did not end the daemon and release its listener")
			case <-time.After(20 * time.Millisecond):
			}
		}
		hostSignalLock(t, filepath.Join(cfg.StateDir, "owner.lock"), false)
		hostSignalLock(t, filepath.Join(f.inventory.ScopeRoot, ".smartdns-process.lock"), false)
		hostSignalLock(t, filepath.Join(f.inventory.JournalDir, "owner.lock"), false)
		assertWitness(t)

		// Explicit fixture intent makes accidental recovery observable. It does
		// not claim the completed start above crashed mid-effect.
		seedCtx, seedCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer seedCancel()
		journal, err := store.OpenJournal(seedCtx, f.inventory.JournalDir)
		if err != nil {
			t.Fatal(err)
		}
		request := lifecycle.Request{TargetID: target.ID, Action: lifecycle.Start}
		body, err := json.Marshal(request)
		if err != nil {
			_ = journal.Close()
			t.Fatal(err)
		}
		digest := sha256.Sum256(body)
		now := time.Now().UTC()
		pending := contract.Operation{ID: processQAID(t), Actor: "uid:" + strconv.Itoa(os.Geteuid()), TargetID: target.ID, Action: "start", BodyDigest: hex.EncodeToString(digest[:]), State: "queued", CreatedAt: now, UpdatedAt: now}
		_, existing, err := journal.AcceptOperation(seedCtx, processQAID(t), pending)
		err = errors.Join(err, journal.Close())
		if err != nil || existing {
			t.Fatalf("could not seed explicit queued fixture: existing=%t %v", existing, err)
		}
		beforeFiles := hostSignalSnapshot(t, f.inventory.ScopeRoot)
		for _, action := range []string{"status", "health"} {
			if r, code := f.call(t, ctl, action, target.ID, ""); code != 1 || r.Format != 0 {
				t.Fatalf("ownerless %s guessed an observation: %+v exit=%d", action, r, code)
			}
		}
		if !reflect.DeepEqual(beforeFiles, hostSignalSnapshot(t, f.inventory.ScopeRoot)) {
			t.Fatal("ownerless observation changed inventory, journal, state or stale endpoint")
		}
		readCtx, readCancel := context.WithTimeout(context.Background(), 2*time.Second)
		stored, err := store.ReadJournalOperation(readCtx, f.inventory.JournalDir, pending.ID)
		readCancel()
		if err != nil || stored.State != "queued" {
			t.Fatalf("ownerless observation recovered/replayed pending intent: %+v %v", stored, err)
		}

		replacement := hostSignalServe(t, ctl, f)
		for range 2 {
			if r, code := f.call(t, ctl, "status", target.ID, ""); code != 0 || r.Runtime != "stopped" || r.OperationID != "" {
				t.Fatalf("explicit serve replayed/adopted a child: %+v exit=%d", r, code)
			}
			if r, code := f.call(t, ctl, "health", target.ID, ""); code != 1 || r.Runtime != "stopped" {
				t.Fatalf("unstarted replacement claimed health: %+v exit=%d", r, code)
			}
			hostSignalNoChild(t, replacement, f)
			hostSignalLock(t, filepath.Join(cfg.StateDir, "owner.lock"), false)
		}
		hostSignalWait(t, replacement, syscall.SIGTERM)
		readCtx, readCancel = context.WithTimeout(context.Background(), 2*time.Second)
		stored, err = store.ReadJournalOperation(readCtx, f.inventory.JournalDir, pending.ID)
		readCancel()
		if err != nil || stored.State != "unknown" {
			t.Fatalf("explicit owner did not preserve its no-replay recovery fence: %+v %v", stored, err)
		}
		assertWitness(t)
	})

	t.Run("cancelled CLI before effect leaves children and journal unchanged", func(t *testing.T) {
		f := newFixture(t)
		target := f.inventory.Targets[0]
		owner := hostSignalServe(t, ctl, f)
		cancelled := func(action string) {
			t.Helper()
			requestID := processQAID(t)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			type response struct {
				code      int
				out, errs string
			}
			done := make(chan response, 1)
			go func() {
				var out, errs bytes.Buffer
				code := cli.Run(ctx, []string{"host", action, "--file", f.file, "--target", target.ID, "--request-id", requestID}, &out, &errs)
				done <- response{code: code, out: out.String(), errs: errs.String()}
			}()
			select {
			case r := <-done:
				if r.code != 1 || r.out != "" || !strings.Contains(r.errs, "host_unavailable") {
					t.Fatalf("cancelled %s returned success/output: exit=%d out=%q err=%q", action, r.code, r.out, r.errs)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("cancelled %s did not honor its context", action)
			}
		}
		before := hostSignalJournalRows(t, f.inventory.JournalDir)
		cancelled("start")
		hostSignalNoChild(t, owner, f)
		if entries, err := os.ReadDir(f.group.configs[target.Role].StateDir); err != nil || len(entries) != 0 {
			t.Fatalf("cancelled start initialized daemon state: entries=%d %v", len(entries), err)
		}
		if !reflect.DeepEqual(before, hostSignalJournalRows(t, f.inventory.JournalDir)) {
			t.Fatal("cancelled start admitted a durable operation")
		}
		if r, code := f.call(t, ctl, "start", target.ID, processQAID(t)); code != 0 || r.State != "succeeded" {
			t.Fatalf("control start failed: %+v exit=%d", r, code)
		}
		pid, original := hostSignalDaemon(t, owner, f)
		before = hostSignalJournalRows(t, f.inventory.JournalDir)
		for _, action := range []string{"stop", "restart"} {
			cancelled(action)
			afterPID, after := hostSignalDaemon(t, owner, f)
			if afterPID != pid || after.started != original.started {
				t.Fatalf("cancelled %s replaced or killed the owned child", action)
			}
			if r, code := f.call(t, ctl, "status", target.ID, ""); code != 0 || r.Runtime != "running" || r.State != "observed" || r.OperationID != "" {
				t.Fatalf("read-only status after cancellation: %+v exit=%d", r, code)
			}
			if r, code := f.call(t, ctl, "health", target.ID, ""); code != 0 || r.Health.Control != "ready" || r.OperationID != "" {
				t.Fatalf("read-only health after cancellation: %+v exit=%d", r, code)
			}
		}
		if !reflect.DeepEqual(before, hostSignalJournalRows(t, f.inventory.JournalDir)) {
			t.Fatal("cancelled stop/restart or read-only status/health mutated the journal")
		}
		hostSignalWait(t, owner, syscall.SIGTERM)
		processQAReleased(t, pid, f.group.configs[target.Role].Listen)
		assertWitness(t)
	})

	t.Run("foreign target and forged PID cannot own a live witness", func(t *testing.T) {
		g := processQAGroupFor(t, executable, pin, contract.RoleExit)
		hostShortGroup(t, g, contract.RoleExit)
		cfg := g.configs[contract.RoleExit]
		cfg.Listen = witnessCfg.Listen
		body, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(g.files[cfg.Role], body, 0600); err != nil {
			t.Fatal(err)
		}
		g.configs[cfg.Role] = cfg
		f := hostSignalInventory(t, g, cfg.Role)
		target := f.inventory.Targets[0]
		// There is no PID-file ownership contract. Even plausible metadata and
		// the real scope-lock inode's contents cannot grant a child handle.
		forged := []byte(strconv.Itoa(witnessCmd.Process.Pid) + "\n")
		metadata := []string{filepath.Join(f.inventory.ScopeRoot, ".smartdns-process.lock"), filepath.Join(f.inventory.ScopeRoot, ".smartdns-host.pid"), filepath.Join(cfg.StateDir, "smartdnsd.pid")}
		for _, path := range metadata {
			if err := os.WriteFile(path, forged, 0600); err != nil {
				t.Fatal(err)
			}
		}
		// A PID injected into the immutable inventory must also fail before a
		// foreground owner, journal or socket is constructed.
		badFile := filepath.Join(f.inventory.ScopeRoot, "forged-host.json")
		badBody := append(append([]byte(nil), f.body[:len(f.body)-1]...), []byte(fmt.Sprintf(",\"pid\":%d}", witnessCmd.Process.Pid))...)
		if err := os.WriteFile(badFile, badBody, 0600); err != nil {
			t.Fatal(err)
		}
		if r, code := hostSignalCLI(t, ctl, "serve", "--file", badFile); code != 1 || r.Format != 0 {
			t.Fatalf("forged PID inventory accepted: %+v exit=%d", r, code)
		}
		for _, path := range []string{f.inventory.JournalDir, filepath.Join(f.inventory.ScopeRoot, ".smartdns-host.sock")} {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("rejected inventory bootstrapped %s: %v", filepath.Base(path), err)
			}
		}
		owner := hostSignalServe(t, ctl, f)
		before := hostSignalJournalRows(t, f.inventory.JournalDir)
		for _, action := range []string{"start", "stop", "restart"} {
			if r, code := f.call(t, ctl, action, witnessCfg.NodeID, processQAID(t)); code != 1 || r.Format != 0 {
				t.Fatalf("foreign target accepted for %s: %+v exit=%d", action, r, code)
			}
			assertWitness(t)
		}
		if !reflect.DeepEqual(before, hostSignalJournalRows(t, f.inventory.JournalDir)) {
			t.Fatal("foreign target entered the canonical journal")
		}
		if r, code := f.call(t, ctl, "stop", target.ID, processQAID(t)); code != 0 || r.State != "succeeded" || r.Runtime != "stopped" {
			t.Fatalf("idle stop treated forged PID metadata as a child: %+v exit=%d", r, code)
		}
		assertWitness(t)
		// The target is authorized, but its configured listener belongs to the
		// independently authenticated witness. Restart's stop phase cannot use
		// that external listener or forged metadata as a process to signal.
		if r, code := f.call(t, ctl, "restart", target.ID, processQAID(t)); code != 1 || r.State != "unknown" || r.Runtime != "stopped" {
			t.Fatalf("occupied foreign listener became an owned daemon: %+v exit=%d", r, code)
		}
		if children := hostSignalChildren(t, owner); len(children) != 0 {
			t.Fatalf("failed foreign-listener start retained a child: %v", children)
		}
		assertWitness(t)
		hostSignalWait(t, owner, syscall.SIGTERM)
		for _, path := range metadata {
			current, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(current, forged) {
				t.Fatalf("forged PID metadata was adopted or rewritten: %s %v", filepath.Base(path), err)
			}
		}
		assertWitness(t)
	})
}
